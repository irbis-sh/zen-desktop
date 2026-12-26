package rulemodifiers

import (
	"net/http"
	"net/url"
	"testing"
)

func TestThirdPartyModifierShouldMatchReq(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		site         string
		dest         string
		want         bool
		wantInverted bool
	}{
		{name: "cross-site script", site: "cross-site", dest: "script", want: true},
		{name: "cross-site frame", site: "cross-site", dest: "iframe", want: true},
		{name: "cross-site page load", site: "cross-site", dest: "document"},
		{name: "same-origin script", site: "same-origin", dest: "script", wantInverted: true},
		{name: "same-site page load", site: "same-site", dest: "document", wantInverted: true},
		{name: "page load without an initiator", site: "none", dest: "document"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := NewRequest(&http.Request{
				Header: http.Header{"Sec-Fetch-Site": []string{tt.site}, "Sec-Fetch-Dest": []string{tt.dest}},
				URL:    &url.URL{Scheme: "https", Host: "example.com"},
			})
			if got := (&ThirdPartyModifier{}).ShouldMatchReq(req); got != tt.want {
				t.Errorf("third-party: ShouldMatchReq() = %t, want %t", got, tt.want)
			}
			if got := (&ThirdPartyModifier{inverted: true}).ShouldMatchReq(req); got != tt.wantInverted {
				t.Errorf("~third-party: ShouldMatchReq() = %t, want %t", got, tt.wantInverted)
			}
		})
	}
}

func TestThirdPartyModifierShouldMatchRes(t *testing.T) {
	t.Parallel()

	m := ThirdPartyModifier{}
	if err := m.Parse("third-party"); err != nil {
		t.Fatal(err)
	}

	res := &http.Response{Request: &http.Request{Header: http.Header{}, URL: &url.URL{Scheme: "https", Host: "example.com"}}}
	res.Request.Header.Set("Sec-Fetch-Site", "cross-site")
	if !m.ShouldMatchRes(res) {
		t.Error("ThirdPartyModifier.ShouldMatchRes(cross-site) = false, want true")
	}
	res.Request.Header.Set("Sec-Fetch-Site", "same-origin")
	if m.ShouldMatchRes(res) {
		t.Error("ThirdPartyModifier.ShouldMatchRes(same-origin) = true, want false")
	}

	inv := ThirdPartyModifier{}
	if err := inv.Parse("~third-party"); err != nil {
		t.Fatal(err)
	}
	res.Request.Header.Set("Sec-Fetch-Site", "cross-site")
	if inv.ShouldMatchRes(res) {
		t.Error("inverted ThirdPartyModifier.ShouldMatchRes(cross-site) = true, want false")
	}
	res.Request.Header.Set("Sec-Fetch-Site", "same-origin")
	if !inv.ShouldMatchRes(res) {
		t.Error("inverted ThirdPartyModifier.ShouldMatchRes(same-origin) = false, want true")
	}

}
