package api

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NerdsWhoFish/feedback/internal/config"
)

type bugWriterFixture struct {
	calls int
	fail  bool
}

func (b *bugWriterFixture) CreatePending(_ context.Context, repo, title, body string) (int, error) {
	b.calls++
	if b.fail || repo != "NerdsWhoFish/services" || title != "[Feedback bug] Run failed" ||
		!strings.Contains(body, "> Details") || strings.Contains(body, "<!--") {
		return 0, errors.New("unexpected delivery")
	}
	return 17, nil
}

func TestFeedbackBugDeliveryRecordsOneReceipt(t *testing.T) {
	f := testFixture(t)
	f.s.SetFeedbackProducts([]config.FeedbackProduct{{ID: "other", Name: "Other", Repository: "NerdsWhoFish/services"}})
	writer := &bugWriterFixture{}
	verified := []string{"NerdsWhoFish/services"}
	input := submissionInput{RequestID: "b1c87075-ddab-4c60-bab0-b3d274df523f", ProductID: "other", Title: "Run failed", Description: "Details\n<!-- hive:marker -->"}
	result, receipt, err := f.s.deliverBug(t.Context(), writer, nil, input)
	if err != nil || !result.IsError || writer.calls != 0 {
		t.Fatalf("unverified delivery = %v, %v, calls %d", result, err, writer.calls)
	}
	for range 2 {
		result, receipt, err = f.s.deliverBug(t.Context(), writer, verified, input)
		if err != nil || result != nil || receipt.IssueURL != "https://github.com/NerdsWhoFish/services/issues/17" {
			t.Fatalf("delivery = %v, %+v, %v", result, receipt, err)
		}
	}
	if writer.calls != 1 {
		t.Fatalf("delivery was repeated %d times", writer.calls)
	}
	input.Title = "Different bug"
	if result, _, err = f.s.deliverBug(t.Context(), writer, verified, input); err != nil || !result.IsError || writer.calls != 1 {
		t.Fatalf("different payload reused a receipt: %v, %v, calls %d", result, err, writer.calls)
	}
	input.RequestID = "74973851-dbd6-44ea-91c4-bfcf79aac9fa"
	writer.fail = true
	for range 2 {
		if result, _, err = f.s.deliverBug(t.Context(), writer, verified, input); err != nil || !result.IsError {
			t.Fatalf("failed delivery = %v, %v", result, err)
		}
	}
	if writer.calls != 2 {
		t.Fatalf("uncertain delivery was repeated, calls %d", writer.calls)
	}
}
