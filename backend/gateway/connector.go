package gateway

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"king/backend/store"
)

type connector struct {
	workspace                    string
	enterprise, globalCA         bool
	base, origin, header, secret string
}

// Use system trust roots and a fresh connection so mutations cannot be replayed
// on a stale pooled connection. Never forward credentials through a redirect.
var adminHTTP = &http.Client{
	Transport:     &http.Transport{DisableKeepAlives: true},
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func newConnector(t store.TargetAccess) (connector, error) {
	u, h, ok := t.Endpoint(t.BaseURL, t.SecretRef)
	if !ok {
		return connector{}, writeUpstream
	}
	secret := os.Getenv(t.SecretRef)
	if !store.ValidCredential(secret) {
		return connector{}, writeUpstream
	}
	u.Host = strings.ToLower(u.Host)
	if u.Scheme == "https" {
		u.Host = strings.TrimSuffix(u.Host, ":443")
	} else {
		u.Host = strings.TrimSuffix(u.Host, ":80")
	}
	c := connector{base: u.String(), origin: u.Scheme + "://" + u.Host, header: h, secret: secret, enterprise: t.Enterprise, globalCA: t.Granted("ca_certificates")}
	if t.WorkspaceID != "" {
		if !workspaceID.MatchString(t.WorkspaceID) || !t.Granted(t.WorkspaceID) {
			return connector{}, writeInvalid
		}
		c.workspace = "/" + t.WorkspaceID
	}
	return c, nil
}

var (
	authFailed        = &writeError{502, "UPSTREAM_AUTH_FAILED"}
	upstreamForbidden = &writeError{403, "UPSTREAM_FORBIDDEN"}
)

func (c connector) do(ctx context.Context, method, path string, body []byte, etag string) (*http.Response, *writeError) {
	if c.workspace != "" && strings.HasPrefix(path, "/ca_certificates") {
		return nil, &writeError{403, "FORBIDDEN"}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path)+path, bytes.NewReader(body))
	if err != nil {
		return nil, writeUpstream
	}
	value := c.secret
	if c.header == "Authorization" {
		value = "Bearer " + value
	}
	req.Header.Set(c.header, value)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasPrefix(etag, `"`) && strings.HasSuffix(etag, `"`) {
		req.Header.Set("If-Match", etag)
	}
	res, err := adminHTTP.Do(req)
	if err != nil {
		if os.IsTimeout(err) {
			return nil, &writeError{504, "UPSTREAM_TIMEOUT"}
		}
		return nil, writeUpstream
	}
	switch res.StatusCode {
	case 401:
		res.Body.Close()
		return nil, authFailed
	case 403:
		res.Body.Close()
		return nil, upstreamForbidden
	}
	return res, nil
}
