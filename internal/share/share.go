// Package share builds and parses self-contained Posluchac track share links.
package share

import (
	"fmt"
	"net/url"
	"strings"
)

// DefaultWebShareBase is the GitHub Pages fallback URL for shared track links.
const DefaultWebShareBase = "https://miffle.github.io/Posluchac/share.html"

// Payload contains the metadata encoded in a Posluchac share link.
type Payload struct {
	InfoHash string `json:"infoHash"`
	FilePath string `json:"filePath"`
	Artist   string `json:"artist,omitempty"`
	Title    string `json:"title,omitempty"`
}

// BuildWebURL encodes a track payload into an HTTPS share URL with web fallback.
func BuildWebURL(p Payload) (string, error) {
	return buildURL(DefaultWebShareBase, p)
}

// BuildDeepLink encodes a track payload into a posluchac:// URI.
func BuildDeepLink(p Payload) (string, error) {
	return buildURL("posluchac://share", p)
}

func buildURL(base string, p Payload) (string, error) {
	hash := strings.TrimSpace(strings.ToLower(p.InfoHash))
	if hash == "" || hash == "local" {
		return "", fmt.Errorf("only torrent tracks can be shared")
	}
	filePath := strings.TrimSpace(p.FilePath)
	if filePath == "" {
		return "", fmt.Errorf("filePath is required")
	}

	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("h", hash)
	q.Set("f", filePath)
	if strings.TrimSpace(p.Artist) != "" {
		q.Set("a", strings.TrimSpace(p.Artist))
	}
	if strings.TrimSpace(p.Title) != "" {
		q.Set("t", strings.TrimSpace(p.Title))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ParseLink parses either a posluchac:// deep link or an HTTPS share URL.
func ParseLink(raw string) (*Payload, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty share link")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid share link: %w", err)
	}

	q := u.Query()
	hash := strings.TrimSpace(strings.ToLower(firstNonEmpty(q.Get("h"), q.Get("infoHash"))))
	filePath := strings.TrimSpace(firstNonEmpty(q.Get("f"), q.Get("file"), q.Get("filePath")))
	artist := strings.TrimSpace(firstNonEmpty(q.Get("a"), q.Get("artist")))
	title := strings.TrimSpace(firstNonEmpty(q.Get("t"), q.Get("title")))

	if hash == "" || hash == "local" {
		return nil, fmt.Errorf("missing torrent infoHash in share link")
	}
	if filePath == "" {
		return nil, fmt.Errorf("missing filePath in share link")
	}

	return &Payload{
		InfoHash: hash,
		FilePath: filePath,
		Artist:   artist,
		Title:    title,
	}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
