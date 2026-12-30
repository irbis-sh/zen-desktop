package rulemodifiers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// DenyAllowModifier implements the denyallow modifier, which keeps a rule from
// applying to requests to the listed domains and their subdomains. Unlike
// $domain, it checks only where a request goes, never the page it comes from.
type DenyAllowModifier struct {
	// suffixes holds each domain with a leading dot, such as ".example.com".
	suffixes []string
}

var _ ConditionModifier = (*DenyAllowModifier)(nil)

func (m *DenyAllowModifier) Parse(modifier string) error {
	_, value, _ := strings.Cut(modifier, "=")
	entries := strings.Split(value, "|")
	m.suffixes = make([]string, len(entries))
	for i, entry := range entries {
		// uBO and AdGuard reject these forms too. Stored as domains, they would
		// match no host, and the rule would block what its author meant to allow.
		// Rejecting empty entries also keeps lists("") false.
		switch {
		case entry == "":
			return errors.New("empty denyallow entry")
		case strings.HasPrefix(entry, "~"):
			return fmt.Errorf("negated denyallow entry %q", entry)
		case strings.Contains(entry, "*"):
			return fmt.Errorf("wildcard denyallow entry %q", entry)
		case strings.HasPrefix(entry, "/"):
			return fmt.Errorf("regexp denyallow entry %q", entry)
		}
		m.suffixes[i] = "." + entry
	}
	return nil
}

// ShouldMatchReq reports whether the rule may apply to req, which is when
// req's host is not listed. For a request matched by a host's CNAME target,
// listing either the target or the host is enough to keep the rule off.
// Otherwise the rule would block an allowed CDN through its own CNAME chain.
func (m *DenyAllowModifier) ShouldMatchReq(req Request) bool {
	// An ordinary request has an empty originalHost, which is never listed.
	return !m.lists(req.URL.Hostname()) && !m.lists(req.originalHost)
}

// ShouldMatchRes reports whether the rule may apply to res, which is when the
// host res was requested from is not listed.
func (m *DenyAllowModifier) ShouldMatchRes(res *http.Response) bool {
	if res.Request == nil {
		return false
	}
	// The host is checked directly, not through NewRequest as other modifiers
	// do: that would parse the Referer and look up the public suffix for nothing.
	return !m.lists(res.Request.URL.Hostname())
}

// lists reports whether host is one of m's domains or a subdomain of one.
func (m *DenyAllowModifier) lists(host string) bool {
	for _, suffix := range m.suffixes {
		if host == suffix[1:] || strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
