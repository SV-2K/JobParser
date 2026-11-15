package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"go.yaml.in/yaml/v3"
)

// Secrets holds credentials kept apart from the main config.
type Secrets struct {
	ClaudeOAuthToken string `yaml:"claude_oauth_token"`
	AnthropicAPIKey  string `yaml:"anthropic_api_key"`
	JoobleAPIKey     string `yaml:"jooble_api_key"`
	SerpAPIKey       string `yaml:"serpapi_api_key"`
}

// BoardKey returns the API key the named job board needs, or "" for a board
// that needs none.
func (s Secrets) BoardKey(board string) string {
	switch board {
	case "jooble":
		return s.JoobleAPIKey
	case "serpapi":
		return s.SerpAPIKey
	}
	return ""
}

// LoadSecrets reads the secrets file. A missing file yields empty Secrets.
func LoadSecrets(path string) (Secrets, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Secrets{}, nil
	}
	if err != nil {
		return Secrets{}, fmt.Errorf("read secrets %s: %w", path, err)
	}
	var s Secrets
	if err := yaml.Unmarshal(raw, &s); err != nil {
		return Secrets{}, fmt.Errorf("parse secrets %s: %w", path, err)
	}
	return s, nil
}
