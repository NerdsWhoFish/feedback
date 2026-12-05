package hiveinbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Uploader struct {
	endpoint string
	token    string
	client   *http.Client
}

// NewUploader uses an operator-provisioned credential scoped to intake.
// The Inbox route and administrative operations are outside that grant.
func NewUploader(endpoint, token string) (*Uploader, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.EscapedPath() != "/api/inbox/uploads" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		token == "" || strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("Hive intake requires an HTTPS uploads endpoint and a scoped credential")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Uploader{
		endpoint: u.String(), token: token, client: &http.Client{Transport: transport,
			Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

// Upload returns the identity of the Inbox item stored by Hive.
func (u *Uploader) Upload(ctx context.Context, filename, markdown string) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		return "", errors.New("could not prepare the Hive upload")
	}
	if _, err = io.WriteString(part, markdown); err != nil {
		return "", errors.New("could not prepare the Hive upload")
	}
	if err = form.Close(); err != nil {
		return "", errors.New("could not finalize the Hive upload")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.endpoint, &body)
	if err != nil {
		return "", errors.New("could not prepare the Hive request")
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+u.token)
	resp, err := u.client.Do(req)
	if err != nil {
		return "", errors.New("Hive upload request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("Hive did not accept the upload (HTTP %d)", resp.StatusCode)
	}
	var receipt struct {
		Results []struct {
			OK     bool   `json:"ok"`
			Source string `json:"source"`
			ItemID string `json:"item_id"`
		} `json:"results"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&receipt) != nil ||
		len(receipt.Results) != 1 || !receipt.Results[0].OK || receipt.Results[0].Source != "upload" ||
		strings.TrimSpace(receipt.Results[0].ItemID) == "" || len(receipt.Results[0].ItemID) > 200 {
		return "", errors.New("Hive did not return an accepted Inbox item")
	}
	return receipt.Results[0].ItemID, nil
}
