package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/NerdsWhoFish/feedback/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pendingBugWriter interface {
	CreatePending(ctx context.Context, repository, title, body string) (int, error)
}

type bugInput struct {
	RequestID   string `json:"request_id" jsonschema:"Stable UUID for this exact report. Reuse the ID if delivery is uncertain."`
	ProductID   string `json:"product_id" jsonschema:"Product ID from list_feedback_products."`
	Title       string `json:"title" jsonschema:"One-line summary of the bug."`
	Description string `json:"description" jsonschema:"Reproduction steps, expected and actual behavior, and relevant context."`
}

type bugReceipt struct {
	RequestID string `json:"request_id"`
	IssueURL  string `json:"issue_url"`
	Status    string `json:"status"`
}

func (s *Server) BugMCP(key string, writer pendingBugWriter, verifiedRepos []string) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "feedback-bugs", Version: "1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "submit_feedback_bug",
		Description: "Create a GitHub issue for the selected product. A Hive reviewer must approve it before work can begin.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in bugInput) (*mcp.CallToolResult, bugReceipt, error) {
		return s.deliverBug(ctx, writer, verifiedRepos, in)
	})
	transport := http.NewCrossOriginProtection().Handler(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 32 << 10, PropagateRequestCancellation: true}))
	digest := sha256.Sum256([]byte(key))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		candidate := sha256.Sum256([]byte(value))
		if !ok || key == "" || subtle.ConstantTimeCompare(digest[:], candidate[:]) != 1 {
			write(w, http.StatusUnauthorized, map[string]string{"error": "bug submission credential required"})
			return
		}
		transport.ServeHTTP(w, r)
	})
}

func (s *Server) deliverBug(ctx context.Context, writer pendingBugWriter, verifiedRepos []string, in bugInput) (*mcp.CallToolResult, bugReceipt, error) {
	in.RequestID = strings.ToLower(strings.TrimSpace(in.RequestID))
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if !idPattern.MatchString(in.RequestID) || !validText(in.Title, 150) || strings.ContainsFunc(in.Title, unicode.IsControl) ||
		!validText(in.Description, 10000) || strings.ContainsRune(in.Description, 0) {
		return bugError("Provide a request UUID, a one-line title, and a description."), bugReceipt{}, nil
	}
	index := slices.IndexFunc(s.feedbackProducts, func(p config.FeedbackProduct) bool { return p.ID == in.ProductID })
	if index < 0 || !slices.Contains(verifiedRepos, s.feedbackProducts[index].Repository) {
		return bugError("Bug submission is unavailable for this product."), bugReceipt{}, nil
	}
	product := s.feedbackProducts[index]
	data, err := json.Marshal(in)
	if err != nil {
		return bugError("Could not prepare the report."), bugReceipt{}, nil
	}
	digest := sha256.Sum256(data)

	var accepted string
	write := s.db.QueryRow(ctx, `INSERT INTO feedback_bug_deliveries(request_id, payload_hash, repository)
		VALUES($1, $2, $3) ON CONFLICT DO NOTHING RETURNING request_id::text`, in.RequestID, digest[:], product.Repository)
	if err := write.Scan(&accepted); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return bugError("Could not record the report for delivery."), bugReceipt{}, nil
		}
		return s.priorBugReceipt(ctx, in.RequestID, digest[:])
	}
	s.metrics.BugDelivery("accepted")

	// Keep submitted text visible as a quotation and prevent it from adding
	// HTML comments that Hive could mistake for metadata.
	description := strings.ReplaceAll(in.Description, "\r\n", "\n")
	description = strings.NewReplacer("\r", "\n", "&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(description)
	body := fmt.Sprintf("Feedback report %s for %s.\n\n> %s", in.RequestID, product.ID, strings.ReplaceAll(description, "\n", "\n> "))
	number, err := writer.CreatePending(ctx, product.Repository, "[Feedback bug] "+strings.ReplaceAll(in.Title, "<", "&lt;"), body)
	if err != nil {
		s.log.ErrorContext(ctx, "feedback bug delivery failed", "request_id", in.RequestID, "repository", product.Repository, "error", err)
		return bugError("Delivery could not be confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
	}

	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	if _, err := s.db.Exec(record, `UPDATE feedback_bug_deliveries SET issue_number=$2 WHERE request_id=$1`, in.RequestID, number); err != nil {
		s.log.ErrorContext(record, "feedback bug receipt could not be stored", "request_id", in.RequestID, "repository", product.Repository, "issue_number", number)
		return bugError("Delivery could not be recorded. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
	}
	s.metrics.BugDelivery("delivered")
	return nil, pendingBugReceipt(in.RequestID, product.Repository, number), nil
}

func (s *Server) priorBugReceipt(ctx context.Context, requestID string, digest []byte) (*mcp.CallToolResult, bugReceipt, error) {
	var stored []byte
	var repo string
	var number *int
	err := s.db.QueryRow(ctx, `SELECT payload_hash, repository, issue_number FROM feedback_bug_deliveries WHERE request_id=$1`, requestID).Scan(&stored, &repo, &number)
	if err != nil {
		return bugError("Could not look up the report."), bugReceipt{}, nil
	}
	if subtle.ConstantTimeCompare(stored, digest) != 1 {
		return bugError("This request ID belongs to different report details."), bugReceipt{}, nil
	}
	if number == nil {
		return bugError("Delivery has not been confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
	}
	return nil, pendingBugReceipt(requestID, repo, *number), nil
}

func pendingBugReceipt(id, repo string, number int) bugReceipt {
	return bugReceipt{RequestID: id, IssueURL: fmt.Sprintf("https://github.com/%s/issues/%d", repo, number), Status: "submitted_for_review"}
}

func bugError(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}
