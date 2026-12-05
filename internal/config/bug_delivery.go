package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
)

type BugDelivery struct {
	GatewayKey     string
	AppID          string
	InstallationID string
	AppKeyFile     string
	VerifiedRepos  []string
}

func loadBugDelivery() (BugDelivery, error) {
	var c BugDelivery
	raw := os.Getenv("FEEDBACK_BUG_VERIFIED_REPOSITORIES")
	if raw == "" {
		return c, nil
	}
	c.GatewayKey = os.Getenv("FEEDBACK_BUG_GATEWAY_KEY")
	c.AppID = os.Getenv("FEEDBACK_BUG_APP_ID")
	c.InstallationID = os.Getenv("FEEDBACK_BUG_INSTALLATION_ID")
	c.AppKeyFile = os.Getenv("FEEDBACK_BUG_APP_KEY_FILE")
	if json.Unmarshal([]byte(raw), &c.VerifiedRepos) != nil || len(c.VerifiedRepos) == 0 {
		return c, errors.New("FEEDBACK_BUG_VERIFIED_REPOSITORIES must be a non-empty JSON array")
	}
	for _, repo := range c.VerifiedRepos {
		if !feedbackRepository.MatchString(repo) {
			return c, errors.New("FEEDBACK_BUG_VERIFIED_REPOSITORIES must contain NerdsWhoFish repositories")
		}
	}
	key, err := base64.RawURLEncoding.DecodeString(c.GatewayKey)
	if err != nil || len(key) < 32 || c.AppID == "" || c.InstallationID == "" || c.AppKeyFile == "" {
		return c, errors.New("the Feedback bug writer requires a dedicated gateway credential and GitHub App installation credentials")
	}
	if c.GatewayKey == os.Getenv("FEEDBACK_CATALOG_KEY") {
		return c, errors.New("the Feedback bug credential must be separate from the catalog credential")
	}
	return c, nil
}
