package rulemodifiers

import (
	"net/http"
)

// ThirdPartyModifier implements the third-party modifier:
// https://docs.irbis.sh/docs/zen/reference/filter-list-syntax/network-rules/#third-party
type ThirdPartyModifier struct {
	inverted bool
}

var _ ConditionModifier = (*ThirdPartyModifier)(nil)

func (m *ThirdPartyModifier) Parse(modifier string) error {
	if modifier[0] == '~' {
		m.inverted = true
	}
	return nil
}

func (m *ThirdPartyModifier) ShouldMatchReq(req Request) bool {
	if req.thirdParty {
		return !m.inverted
	}
	// https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Sec-Fetch-Site
	switch req.Header.Get("Sec-Fetch-Site") {
	case "cross-site":
		// A page opened from another site isn't embedded in it, so it isn't third-party.
		// The clicked-link check in NetworkRules.ModifyReq doesn't cover this, because
		// Safari doesn't send Sec-Fetch-User. ~third-party must not match either, or its
		// rules would block those clicks.
		//
		// This also lets through script-driven redirects and pop-ups, even for rules with
		// $all or $document, because Safari's clicks look the same.
		return !m.inverted && req.Header.Get("Sec-Fetch-Dest") != "document"
	case "same-origin", "same-site":
		return m.inverted
	default:
		return false
	}
}

// ShouldMatchRes reports whether m matches res.
func (m *ThirdPartyModifier) ShouldMatchRes(res *http.Response) bool {
	if res.Request == nil {
		return false
	}
	// Reuse the request-side logic so response matching stays in sync with
	// request matching.
	return m.ShouldMatchReq(NewRequest(res.Request))
}
