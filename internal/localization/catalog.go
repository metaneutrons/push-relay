// Package localization validates app-owned notification catalogs and their named arguments.
package localization

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var (
	eventName   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	androidName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,99}$`)
)

type parameter struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Min    *int64   `json:"min"`
	Max    *int64   `json:"max"`
	Values []string `json:"values"`
}

// Catalog is pinned per app at startup. Text lives in the app bundle, and the
// source messages here establish which resource keys may be requested.
type Catalog struct {
	Version     int                          `json:"version"`
	Title       string                       `json:"title"`
	Category    string                       `json:"category"`
	Messages    map[string]map[string]string `json:"messages"`
	AndroidKeys map[string]string            `json:"androidKeys"`
	Parameters  map[string][]parameter       `json:"parameters"`
}

func Parse(data []byte) (*Catalog, error) {
	var catalog Catalog
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&catalog); err != nil {
		return nil, fmt.Errorf("localization catalog: %w", err)
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF {
		return nil, fmt.Errorf("localization catalog: expected one JSON document")
	}
	if catalog.Version < 1 || !validLabel(catalog.Title, 100) || len(catalog.Messages) == 0 {
		return nil, fmt.Errorf("localization catalog: missing version, title or messages")
	}
	if catalog.Category != "" && !eventName.MatchString(catalog.Category) {
		return nil, fmt.Errorf("localization catalog: invalid category")
	}
	for key, texts := range catalog.Messages {
		if key == "live" || !eventName.MatchString(key) || len(texts) == 0 {
			return nil, fmt.Errorf("localization catalog: invalid message %q", key)
		}
		for locale, value := range texts {
			if locale == "" || strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("localization catalog: missing language or text for %q", key)
			}
		}
	}
	for event, key := range catalog.AndroidKeys {
		if !catalog.Has(event) || !androidName.MatchString(key) {
			return nil, fmt.Errorf("localization catalog: invalid Android key for %q", event)
		}
	}
	for event, rules := range catalog.Parameters {
		if !catalog.Has(event) || len(rules) > 8 {
			return nil, fmt.Errorf("localization catalog: invalid parameters for %q", event)
		}
		seen := map[string]bool{}
		for _, rule := range rules {
			if !eventName.MatchString(rule.Name) || seen[rule.Name] || !rule.valid() {
				return nil, fmt.Errorf("localization catalog: invalid parameter %q for %q", rule.Name, event)
			}
			seen[rule.Name] = true
		}
	}
	return &catalog, nil
}

func validLabel(text string, maxBytes int) bool {
	return strings.TrimSpace(text) != "" && len(text) <= maxBytes &&
		strings.IndexFunc(text, unicode.IsControl) == -1
}

func (p parameter) valid() bool {
	switch p.Type {
	case "integer":
		return p.Min != nil && p.Max != nil && *p.Min <= *p.Max && len(p.Values) == 0
	case "enum":
		if p.Min != nil || p.Max != nil || len(p.Values) == 0 || len(p.Values) > 32 {
			return false
		}
		for _, value := range p.Values {
			if !validLabel(value, 64) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (c *Catalog) Has(event string) bool { return c != nil && c.Messages[event] != nil }

// Resolve returns arguments in catalog order. The request names them so a JSON
// object's order cannot change what the phone substitutes into the message.
func (c *Catalog) Resolve(event, platform string, supplied map[string]json.RawMessage) (string, []string, error) {
	key := event
	if platform == "android" {
		if override := c.AndroidKeys[event]; override != "" {
			key = override
		}
		if !androidName.MatchString(key) {
			return "", nil, fmt.Errorf("event has no Android resource key")
		}
	}
	rules := c.Parameters[event]
	if len(supplied) != len(rules) {
		return "", nil, fmt.Errorf("localization parameters do not match the catalog")
	}
	args := make([]string, 0, len(rules))
	for _, rule := range rules {
		raw, ok := supplied[rule.Name]
		if !ok {
			return "", nil, fmt.Errorf("missing localization parameter %s", rule.Name)
		}
		switch rule.Type {
		case "integer":
			n, err := strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64)
			if err != nil || n < *rule.Min || n > *rule.Max {
				return "", nil, fmt.Errorf("invalid localization parameter %s", rule.Name)
			}
			args = append(args, strconv.FormatInt(n, 10))
		case "enum":
			var value string
			if err := json.Unmarshal(raw, &value); err != nil || !slices.Contains(rule.Values, value) {
				return "", nil, fmt.Errorf("invalid localization parameter %s", rule.Name)
			}
			args = append(args, value)
		}
	}
	return key, args, nil
}
