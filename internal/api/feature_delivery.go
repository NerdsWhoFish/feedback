package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type featureUploader interface {
	Upload(ctx context.Context, filename, markdown string) (string, error)
}

type featureReceipt struct {
	RequestID string `json:"request_id"`
	ItemID    string `json:"item_id"`
	Source    string `json:"source"`
	Status    string `json:"status"`
}

func (s *Server) FeatureMCP(key string, uploader featureUploader) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "feedback-features", Version: "1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "submit_feedback_feature",
		Description: "Submit a feature request for the selected product to the Hive inbox for a reviewer.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in submissionInput) (*mcp.CallToolResult, featureReceipt, error) {
		return s.deliverFeature(ctx, uploader, in)
	})
	return submissionMCP(server, key)
}

func (s *Server) deliverFeature(ctx context.Context, uploader featureUploader, in submissionInput) (*mcp.CallToolResult, featureReceipt, error) {
	if !in.normalize() {
		return submissionError("Provide a request UUID, a one-line title, and a description."), featureReceipt{}, nil
	}
	product, found := s.submissionProduct(in.ProductID)
	if !found {
		return submissionError("Feature submission is unavailable for this product."), featureReceipt{}, nil
	}
	data, err := json.Marshal(in)
	if err != nil {
		return submissionError("Could not prepare the request."), featureReceipt{}, nil
	}
	digest := sha256.Sum256(data)

	var accepted string
	reservation := s.db.QueryRow(ctx, `INSERT INTO feedback_feature_deliveries(request_id, payload_hash, product_id)
		VALUES($1, $2, $3) ON CONFLICT DO NOTHING RETURNING request_id::text`, in.RequestID, digest[:], product.ID)
	if err = reservation.Scan(&accepted); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return submissionError("Could not record the request for delivery."), featureReceipt{}, nil
		}
		return s.priorFeatureReceipt(ctx, in.RequestID, digest[:])
	}
	s.metrics.FeatureDelivery("accepted")

	title := strings.Join(strings.Fields(product.Name), " ")
	markdown := fmt.Sprintf("# [%s] %s\n\nProduct ID: %s\n\nFeedback request ID: %s\n\n> %s\n",
		quoteSubmissionText(title), quoteSubmissionText(in.Title), product.ID, in.RequestID, quoteSubmissionText(in.Description))
	item, err := uploader.Upload(ctx, "feedback-"+in.RequestID+".md", markdown)
	if err != nil {
		s.log.ErrorContext(ctx, "feedback feature delivery failed", "request_id", in.RequestID, "product", product.ID, "error", err)
		return submissionError("Inbox delivery could not be confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), featureReceipt{}, nil
	}
	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	if _, err := s.db.Exec(record, `UPDATE feedback_feature_deliveries SET inbox_item_id=$2 WHERE request_id=$1`, in.RequestID, item); err != nil {
		s.log.ErrorContext(record, "feedback feature receipt could not be stored", "request_id", in.RequestID, "product", product.ID)
		return submissionError("Inbox delivery could not be recorded. Keep the request ID and ask a reviewer to check it before resubmitting."), featureReceipt{}, nil
	}
	s.metrics.FeatureDelivery("delivered")
	return nil, inboxReceipt(in.RequestID, item), nil
}

func (s *Server) priorFeatureReceipt(ctx context.Context, requestID string, digest []byte) (*mcp.CallToolResult, featureReceipt, error) {
	var stored []byte
	var item *string
	err := s.db.QueryRow(ctx, `SELECT payload_hash, inbox_item_id FROM feedback_feature_deliveries WHERE request_id=$1`, requestID).Scan(&stored, &item)
	if err != nil {
		return submissionError("Could not look up the request."), featureReceipt{}, nil
	}
	if subtle.ConstantTimeCompare(stored, digest) != 1 {
		return submissionError("This request ID belongs to different request details."), featureReceipt{}, nil
	}
	if item == nil {
		return submissionError("Inbox delivery has not been confirmed. Keep the request ID and ask a reviewer to check it before resubmitting."), featureReceipt{}, nil
	}
	return nil, inboxReceipt(requestID, *item), nil
}

func inboxReceipt(id, item string) featureReceipt {
	return featureReceipt{RequestID: id, ItemID: item, Source: "upload", Status: "received_by_hive"}
}
