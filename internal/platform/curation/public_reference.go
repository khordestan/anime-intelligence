package curation

import (
	"net/url"
	"regexp"
	"strings"
)

// A published citation is an explicit editorial decision, not a way to
// publish legacy references. This only checks URL shape; it neither fetches
// the link nor verifies rights, public reachability or the reviewed facts.
var publicHostname = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,62}$`)

func IsPublicReference(raw string) bool {
	if len(raw) == 0 || len(raw) > 2048 || strings.ContainsAny(raw, "?#\\") || strings.TrimSpace(raw) != raw {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Host != u.Hostname() {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if !publicHostname.MatchString(host) || strings.HasSuffix(host, ".home.arpa") {
		return false
	}
	for _, reserved := range []string{".example", ".internal", ".invalid", ".local", ".localhost", ".test"} {
		if strings.HasSuffix(host, reserved) {
			return false
		}
	}
	return true
}
