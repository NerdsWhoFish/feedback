package hiveinbox

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUploadRequiresAStoredItemReceipt(t *testing.T) {
	const markdown = "# [Other] A request\n\nProduct ID: other\n\nDescription"
	for _, tc := range []struct {
		name string
		code int
		body string
		item string
	}{
		{"accepted", 201, `{"results":[{"ok":true,"source":"upload","item_id":"u-17"}]}`, "u-17"},
		{"queued", 202, `{"results":[{"ok":true,"source":"upload","item_id":"u-17"}]}`, ""},
		{"rejected", 201, `{"results":[{"ok":false,"source":"upload","item_id":"u-17"}]}`, ""},
		{"unidentified", 201, `{"results":[{"ok":true,"source":"upload"}]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/api/inbox/uploads" ||
					r.Header.Get("Authorization") != "Bearer upload-token" {
					t.Error("unexpected Hive request")
				}
				part, header, err := r.FormFile("file")
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				defer part.Close()
				data, err := io.ReadAll(part)
				if err != nil || header.Filename != "feedback-request.md" || string(data) != markdown {
					t.Errorf("unexpected upload: %v, %v", header, err)
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			u, err := NewUploader(server.URL+"/api/inbox/uploads", "upload-token")
			if err != nil {
				t.Fatal(err)
			}
			u.client.Transport = server.Client().Transport
			item, err := u.Upload(t.Context(), "feedback-request.md", markdown)
			if item != tc.item || (err != nil) != (tc.item == "") {
				t.Fatalf("receipt = %q, %v", item, err)
			}
		})
	}
}
