package rulemodifiers

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

func TestNewRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		referer   string
		dest      string
		wantHosts []domainHost
	}{
		{"valid Referer", "https://www.example.co.uk/page", "script", []domainHost{{"www.example.co.uk", "example"}}},
		{"Referer with port", "https://example.com:8443/", "script", []domainHost{{"example.com", "example"}}},
		{"IPv6 Referer", "https://[::1]:8080/", "script", []domainHost{{"::1", ""}}},
		{"no Referer", "", "script", []domainHost{{"request.example.com", "example"}}},
		{"Referer without scheme", "example.com/page", "script", []domainHost{{"", ""}}},
		{"unparsable Referer", "https://example.com:abc/", "script", nil},
		{"Referer is a public suffix", "https://co.uk/", "script", []domainHost{{"co.uk", ""}}},
		{"Referer without a dot", "http://localhost/", "script", []domainHost{{"localhost", ""}}},
		{"page load", "https://other.org/", "document", []domainHost{{"other.org", "other"}, {"request.example.com", "example"}}},
		{"page load without a Referer", "", "document", []domainHost{{"request.example.com", "example"}}},
		{"page load with unparsable Referer", "https://example.com:abc/", "document", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := &http.Request{
				URL:    &url.URL{Scheme: "https", Host: "request.example.com:8443"},
				Header: http.Header{"Sec-Fetch-Dest": []string{tt.dest}},
			}
			if tt.referer != "" {
				req.Header.Set("Referer", tt.referer)
			}

			if got := NewRequest(req).domainHosts; !slices.Equal(got, tt.wantHosts) {
				t.Errorf("NewRequest().domainHosts = %q, want %q", got, tt.wantHosts)
			}
		})
	}
}
