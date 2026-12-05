package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/NerdsWhoFish/feedback/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type submissionInput struct {
	RequestID   string `json:"request_id" jsonschema:"Stable UUID for this exact submission. Reuse the ID if delivery is uncertain."`
	ProductID   string `json:"product_id" jsonschema:"Product ID from list_feedback_products."`
	Title       string `json:"title" jsonschema:"One-line summary."`
	Description string `json:"description" jsonschema:"Request details and relevant context."`
}

func (in *submissionInput) normalize() bool {
	in.RequestID = strings.ToLower(strings.TrimSpace(in.RequestID))
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	return idPattern.MatchString(in.RequestID) && validText(in.Title, 150) && !strings.ContainsFunc(in.Title, unicode.IsControl) &&
		validText(in.Description, 10000) && !strings.ContainsRune(in.Description, 0)
}

func (s *Server) submissionProduct(id string) (config.FeedbackProduct, bool) {
	index := slices.IndexFunc(s.feedbackProducts, func(p config.FeedbackProduct) bool { return p.ID == id })
	if index < 0 {
		return config.FeedbackProduct{}, false
	}
	return s.feedbackProducts[index], true
}

// Escape HTML comments so submitted text cannot impersonate Hive metadata.
func quoteSubmissionText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\n", "\n> ").Replace(text)
}

func submissionMCP(server *mcp.Server, key string) http.Handler {
	transport := http.NewCrossOriginProtection().Handler(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 32 << 10, PropagateRequestCancellation: true}))
	digest := sha256.Sum256([]byte(key))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		candidate := sha256.Sum256([]byte(value))
		if !ok || key == "" || subtle.ConstantTimeCompare(digest[:], candidate[:]) != 1 {
			write(w, http.StatusUnauthorized, map[string]string{"error": "submission credential required"})
			return
		}
		transport.ServeHTTP(w, r)
	})
}

func submissionError(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}
