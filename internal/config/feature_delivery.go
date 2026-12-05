package config

import (
	"encoding/base64"
	"errors"
	"os"
)

type FeatureDelivery struct {
	GatewayKey string
	InboxURL   string
	InboxToken string
}

func loadFeatureDelivery() (FeatureDelivery, error) {
	var c FeatureDelivery
	c.InboxURL = os.Getenv("FEEDBACK_HIVE_INTAKE_URL")
	if c.InboxURL == "" {
		return c, nil
	}
	c.InboxToken = os.Getenv("FEEDBACK_HIVE_INTAKE_TOKEN")
	c.GatewayKey = os.Getenv("FEEDBACK_FEATURE_GATEWAY_KEY")
	key, err := base64.RawURLEncoding.DecodeString(c.GatewayKey)
	if err != nil || len(key) < 32 || c.InboxToken == "" {
		return c, errors.New("Feedback Hive intake requires scoped intake and gateway credentials")
	}
	if c.GatewayKey == c.InboxToken || c.GatewayKey == os.Getenv("FEEDBACK_CATALOG_KEY") ||
		c.GatewayKey == os.Getenv("FEEDBACK_BUG_GATEWAY_KEY") {
		return c, errors.New("the feature submission credential must be separate from other Feedback credentials")
	}
	return c, nil
}
