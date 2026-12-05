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

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pendingBugWriter interface {
	CreatePending(ctx context.Context, repository, title, body string) (int, error)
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
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in submissionInput) (*mcp.CallToolResult, bugReceipt, error) {
		return s.deliverBug(ctx, writer, verifiedRepos, in)
	})
	return submissionMCP(server, key)
}

func (s *Server) deliverBug(ctx context.Context, writer pendingBugWriter, verifiedRepos []string, in submissionInput) (*mcp.CallToolResult, bugReceipt, error) {
	if !in.normalize() {
		return submissionError("Provide a request UUID, a one-line title, and a description."), bugReceipt{}, nil
	}
	product, found := s.submissionProduct(in.ProductID)
	if !found || !slices.Contains(verifiedRepos, product.Repository) {
		return submissionError("Bug submission is unavailable for this product."), bugReceipt{}, nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		return submissionError("Could not prepare the report."), bugReceipt{}, nil
	}
	digest := sha256.Sum256(data)

	var accepted string
	write := s.db.QueryRow(ctx, `INSERT INTO feedback_bug_deliveries(request_id, payload_hash, repository)
		VALUES($1, $2, $3) ON CONFLICT DO NOTHING RETURNING request_id::text`, in.RequestID, digest[:], product.Repository)
	if err := write.Scan(&accepted); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return submissionError("Could not record the report for delivery."), bugReceipt{}, nil
		}
		return s.priorBugReceipt(ctx, in.RequestID, digest[:])
	}
	s.metrics.BugDelivery("accepted")

	body := fmt.Sprintf("Feedback report %s for %s.\n\n> %s", in.RequestID, product.ID, quoteSubmissionText(in.Description))
	number, err := writer.CreatePending(ctx, product.Repository, "[Feedback bug] "+strings.ReplaceAll(in.Title, "<", "&lt;"), body)
	if err != nil {
		s.log.ErrorContext(ctx, "feedback bug delivery failed", "request_id", in.RequestID, "repository", product.Repository, "error", err)
		return submissionError("Delivery could not be confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
	}

	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	if _, err := s.db.Exec(record, `UPDATE feedback_bug_deliveries SET issue_number=$2 WHERE request_id=$1`, in.RequestID, number); err != nil {
		s.log.ErrorContext(record, "feedback bug receipt could not be stored", "request_id", in.RequestID, "repository", product.Repository, "issue_number", number)
		return submissionError("Delivery could not be recorded. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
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
		return submissionError("Could not look up the report."), bugReceipt{}, nil
	}
	if subtle.ConstantTimeCompare(stored, digest) != 1 {
		return submissionError("This request ID belongs to different report details."), bugReceipt{}, nil
	}
	if number == nil {
		return submissionError("Delivery has not been confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), bugReceipt{}, nil
	}
	return nil, pendingBugReceipt(requestID, repo, *number), nil
}

func pendingBugReceipt(id, repo string, number int) bugReceipt {
	return bugReceipt{RequestID: id, IssueURL: fmt.Sprintf("https://github.com/%s/issues/%d", repo, number), Status: "submitted_for_review"}
}
