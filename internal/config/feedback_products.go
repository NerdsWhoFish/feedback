package config

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

type FeedbackProduct struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Repository string `json:"repository"`
}

const defaultFeedbackProducts = `[
	{"id":"platform","name":"Platform","repository":"NerdsWhoFish/platform"},
	{"id":"pressroom","name":"Pressroom","repository":"NerdsWhoFish/pressroom"},
	{"id":"websites","name":"Websites","repository":"NerdsWhoFish/websites"},
	{"id":"outrigger","name":"Google Ads","repository":"NerdsWhoFish/outrigger"},
	{"id":"fishfinder","name":"Lead Finder","repository":"NerdsWhoFish/fishfinder"},
	{"id":"feedback","name":"Feedback","repository":"NerdsWhoFish/feedback"}
]`

var (
	feedbackProductID  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	feedbackRepository = regexp.MustCompile(`^NerdsWhoFish/[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
)

func loadFeedbackProducts(raw string) ([]FeedbackProduct, error) {
	var products []FeedbackProduct
	if err := json.Unmarshal([]byte(raw), &products); err != nil || products == nil {
		return nil, errors.New("FEEDBACK_PRODUCTS must be a JSON array of products")
	}
	seen := map[string]bool{"other": true}
	for _, product := range products {
		if !feedbackProductID.MatchString(product.ID) || seen[product.ID] ||
			strings.TrimSpace(product.Name) == "" || !feedbackRepository.MatchString(product.Repository) {
			return nil, errors.New("FEEDBACK_PRODUCTS requires unique product IDs, names and NerdsWhoFish repositories. Other is reserved")
		}
		seen[product.ID] = true
	}
	return append(products, FeedbackProduct{ID: "other", Name: "Other", Repository: "NerdsWhoFish/services"}), nil
}
