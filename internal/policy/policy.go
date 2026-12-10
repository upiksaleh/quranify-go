// Package policy enforces the content rules for Quranify media: it may only
// be streamed for personal listening, never downloaded, cached or mirrored,
// and the Quranify /api/ endpoints are never called.
package policy

import (
	"errors"
	"net/url"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/i18n"
)

var forbiddenHosts = map[string]bool{
	"quranify.pro": true, "www.quranify.pro": true, "media.quranify.pro": true,
	"media-gateway.quranify.pro": true, "hls.quranify.pro": true, "cdn.quranify.pro": true,
	"api.quranify.pro": true, "quranify.com": true, "www.quranify.com": true, "media.quranify.com": true,
}

// Host returns the lowercase host of an http(s) URL without port or
// credentials, or "" when it cannot be determined.
func Host(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// IsQuranifyMedia reports whether raw points at a Quranify site or media host.
func IsQuranifyMedia(raw string) bool {
	h := Host(raw)
	if h == "" {
		return false
	}
	return forbiddenHosts[h] || strings.HasSuffix(h, ".quranify.pro") || strings.HasSuffix(h, ".quranify.com") ||
		(strings.HasSuffix(h, ".r2.dev") && strings.Contains(strings.ToLower(raw), "quranify"))
}

// IsQuranifyAPI reports whether raw is a Quranify API endpoint, which is
// disallowed by its robots.txt.
func IsQuranifyAPI(raw string) bool {
	h := Host(raw)
	switch {
	case h == "quranify.pro" || h == "www.quranify.pro":
		u, _ := url.Parse(raw)
		p := u.EscapedPath()
		return p == "/api" || strings.HasPrefix(p, "/api/")
	case strings.HasPrefix(h, "api") && strings.HasSuffix(h, ".quranify.pro"):
		return true
	}
	return false
}

// ErrDownloadForbidden is returned when a download targets Quranify media.
var ErrDownloadForbidden = errors.New("quranify media may not be downloaded")

// DownloadError is the localised refusal message.
func DownloadError() error {
	return &localized{key: "policy.noDownload", base: ErrDownloadForbidden}
}

// CheckPlayable rejects Quranify media unless streaming it was requested
// explicitly.
func CheckPlayable(source string, allowQuranifyStream bool) error {
	if IsQuranifyMedia(source) && !allowQuranifyStream {
		return &localized{key: "policy.streamOnly", base: ErrDownloadForbidden}
	}
	return nil
}

type localized struct {
	key  string
	base error
}

func (e *localized) Error() string { return i18n.T(e.key) }
func (e *localized) Unwrap() error { return e.base }
