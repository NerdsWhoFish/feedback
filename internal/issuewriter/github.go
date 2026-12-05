package issuewriter

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const pendingLabel = "decision-needed"

type GitHub struct {
	appID        string
	installation int64
	signer       jose.Signer
	api          string
	client       *http.Client
}

func NewGitHub(appID, installation, keyFile string) (*GitHub, error) {
	id, err := strconv.ParseInt(appID, 10, 64)
	install, installErr := strconv.ParseInt(installation, 10, 64)
	if err != nil || installErr != nil || id <= 0 || install <= 0 {
		return nil, errors.New("Feedback bug writer requires valid GitHub App and installation IDs")
	}
	data, err := os.ReadFile(keyFile)
	block, _ := pem.Decode(data)
	if err != nil || block == nil {
		return nil, errors.New("Feedback bug writer requires a GitHub App PEM file")
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		var parsed any
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = parsed.(*rsa.PrivateKey)
	}
	if err != nil || key == nil || key.N.BitLen() < 2048 {
		return nil, errors.New("invalid GitHub App signing key")
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		return nil, errors.New("could not initialize GitHub App signer")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &GitHub{
		appID: appID, installation: install, signer: signer, api: "https://api.github.com",
		client: &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (g *GitHub) CreatePending(ctx context.Context, repo, title, body string) (int, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner != "NerdsWhoFish" || name == "" || strings.Contains(name, "/") {
		return 0, errors.New("invalid bug repository")
	}
	now := time.Now()
	token, err := jwt.Signed(g.signer).Claims(jwt.Claims{
		Issuer: g.appID, IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), Expiry: jwt.NewNumericDate(now.Add(5 * time.Minute)),
	}).Serialize()
	if err != nil {
		return 0, errors.New("could not sign GitHub App assertion")
	}
	var installation struct {
		Token        string            `json:"token"`
		Permissions  map[string]string `json:"permissions"`
		Repositories []struct {
			FullName string `json:"full_name"`
		} `json:"repositories"`
	}
	err = g.request(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", g.installation), token, map[string]any{
		"repositories": []string{name},
		"permissions":  map[string]string{"issues": "write"},
	}, http.StatusCreated, &installation)
	if err != nil {
		return 0, err
	}
	if installation.Token == "" || installation.Permissions["issues"] != "write" ||
		len(installation.Repositories) != 1 || !strings.EqualFold(installation.Repositories[0].FullName, repo) {
		return 0, errors.New("GitHub installation token did not confirm repository-scoped issue write access")
	}

	path := "/repos/" + repo
	var label struct {
		Name string `json:"name"`
	}
	err = g.request(ctx, http.MethodGet, path+"/labels/"+pendingLabel, installation.Token, nil, http.StatusOK, &label)
	if err != nil || label.Name != pendingLabel {
		return 0, errors.New("GitHub pending label is unavailable")
	}

	var issue struct {
		Number int `json:"number"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	err = g.request(ctx, http.MethodPost, path+"/issues", installation.Token, map[string]any{
		"title": title, "body": body, "labels": []string{pendingLabel},
	}, http.StatusCreated, &issue)
	if err != nil {
		return 0, err
	}
	if issue.Number <= 0 || !slices.ContainsFunc(issue.Labels, func(label struct {
		Name string `json:"name"`
	}) bool {
		return label.Name == pendingLabel
	}) {
		return 0, errors.New("GitHub did not confirm that the issue was created with the pending label")
	}
	return issue.Number, nil
}

func (g *GitHub) request(ctx context.Context, method, path, token string, input any, wantStatus int, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.api+path, body)
	if err != nil {
		return errors.New("could not construct GitHub request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.client.Do(req)
	if err != nil {
		return errors.New("GitHub request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != wantStatus {
		return fmt.Errorf("GitHub request returned HTTP %d", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(output); err != nil {
		return errors.New("GitHub returned an invalid response")
	}
	return nil
}
