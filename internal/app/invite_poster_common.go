package app

import (
	"net/url"
	"strings"
)

const (
	posterWidth  = 1080
	posterHeight = 1440

	posterWeightRegular = 400
	posterWeightMedium  = 500
	posterWeightBold    = 700
	posterWeightBlack   = 900

	posterHomeURL = "https://go.tilemcu.com"
)

// invitePosterLink returns the registration link encoded in the poster QR
// code. The web app reads ?invite= and pre-fills the register dialog.
func invitePosterLink(code string) string {
	code = normalizeInviteCodeInput(code)
	if code == "" {
		return posterHomeURL + "/"
	}
	return posterHomeURL + "/?invite=" + url.QueryEscape(code)
}

// parseInviteCodeFromURL extracts a valid invite code from a landing URL.
func parseInviteCodeFromURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	q := u.Query()
	code := normalizeInviteCodeInput(q.Get("invite"))
	if code == "" {
		if frags, err := url.ParseQuery(strings.TrimPrefix(u.Fragment, "#")); err == nil {
			code = normalizeInviteCodeInput(frags.Get("invite"))
		}
	}
	if len(code) != 6 {
		return ""
	}
	return code
}

// normalizeInviteCodeInput canonicalizes user-entered invite codes.
func normalizeInviteCodeInput(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
