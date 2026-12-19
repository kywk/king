package store

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Omitted fields preserve existing Bearer manifests and their import digests.
type Connection struct {
	AuthType          string `json:"authType,omitempty"`
	HeaderName        string `json:"headerName,omitempty"`
	ConnectionVersion int64  `json:"connectionVersion,omitempty"`
}

var prefixPattern = regexp.MustCompile(`^(/[A-Za-z0-9_~-][A-Za-z0-9_.~-]*)*$`)

// Endpoint checks both imported targets and existing rows before resolving a secret.
func (c Connection) Endpoint(base, ref string) (*url.URL, string, bool) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(base, "?#") || u.EscapedPath() != u.Path || !prefixPattern.MatchString(u.Path) ||
		!(u.Scheme == "https" || u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost")) ||
		!secretPattern.MatchString(ref) || c.ConnectionVersion < 0 {
		return nil, "", false
	}
	// Policy pins the exact name per target, within this closed set.
	h := c.HeaderName
	if strings.IndexFunc(h, func(r rune) bool { return r > 127 }) >= 0 {
		return nil, "", false
	}
	switch c.AuthType {
	case "", "bearer":
		return u, "Authorization", h == ""
	case "api_key":
		if h == "" {
			h = "apikey"
		}
		return u, h, strings.EqualFold(h, "apikey") || strings.EqualFold(h, "X-API-Key")
	case "user_token":
		if h == "" {
			h = "Kong-Admin-Token"
		}
		return u, h, strings.EqualFold(h, "Kong-Admin-Token") || strings.EqualFold(h, "X-Kong-Admin-Token")
	}
	return nil, "", false
}

func (t Target) approved(slug string, o ImportOptions) bool {
	_, _, ok := t.Endpoint(t.BaseURL, t.SecretRef)
	return ok && o.Policy.Targets[slug] == t && o.HasSecret(t.SecretRef)
}

// ValidCredential rejects values that HTTP would trim or reject.
func ValidCredential(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && strings.IndexFunc(value, func(r rune) bool { return r < 32 || r == 127 }) < 0
}
