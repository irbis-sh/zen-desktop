package rulemodifiers

import (
	"net/http"
	"net/url"
	"testing"
)

func TestDenyAllowModifierParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		modifier string
		wantErr  bool
	}{
		{"one domain", "denyallow=x.com", false},
		{"several domains", "denyallow=x.com|y.com", false},
		{"no value", "denyallow=", true},
		{"empty entry", "denyallow=x.com||y.com", true},
		{"trailing separator", "denyallow=x.com|", true},
		{"negated entry", "denyallow=~x.com", true},
		{"wildcard entry", "denyallow=x.*", true},
		{"leading wildcard entry", "denyallow=*.x.com", true},
		{"regexp entry", `denyallow=/x\.com/`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var m DenyAllowModifier
			if err := m.Parse(tt.modifier); (err != nil) != tt.wantErr {
				t.Errorf("Parse(%q) = %v, want error: %t", tt.modifier, err, tt.wantErr)
			}
		})
	}
}

func TestDenyAllowModifierShouldMatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		host string
		want bool
	}{
		{"listed domain", "x.com", false},
		{"subdomain of a listed domain", "cdn.x.com", false},
		{"second listed domain", "y.com", false},
		{"unlisted domain", "z.com", true},
		{"domain ending in a listed one", "notx.com", true},
		{"parent of a listed domain", "com", true},
		{"listed domain with a port", "x.com:8443", false},
	}

	m := newDenyAllowModifier(t, "denyallow=x.com|y.com")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := &http.Request{URL: &url.URL{Scheme: "https", Host: tt.host}}
			if got := m.ShouldMatchReq(NewRequest(req)); got != tt.want {
				t.Errorf("ShouldMatchReq(%q) = %t, want %t", tt.host, got, tt.want)
			}
			if got := m.ShouldMatchRes(&http.Response{Request: req}); got != tt.want {
				t.Errorf("ShouldMatchRes(%q) = %t, want %t", tt.host, got, tt.want)
			}
		})
	}
}

func newDenyAllowModifier(t *testing.T, modifier string) *DenyAllowModifier {
	t.Helper()

	var m DenyAllowModifier
	if err := m.Parse(modifier); err != nil {
		t.Fatalf("Parse(%q) = %v", modifier, err)
	}
	return &m
}
