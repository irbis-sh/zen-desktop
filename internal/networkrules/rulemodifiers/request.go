package rulemodifiers

import (
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Request is what rules are matched against. Every rule checks the same request,
// so values that cost something to derive are worked out once, not per rule.
type Request struct {
	*http.Request
	// domainHosts holds the hosts $domain is checked against. It is nil when the Referer
	// can't be parsed. No $domain rule matches then, inverted ones included.
	domainHosts []domainHost
	// Query is the request's parsed query, or nil if it has none. Rules are
	// matched against it before any of them runs; ModifyReq then removes
	// parameters from it.
	Query url.Values
	// thirdParty is true when the request is known to be third-party, whatever its
	// headers say. When it is false, ThirdPartyModifier decides from the headers.
	thirdParty bool
	// originalHost is set by WithHost to the host it replaced, whose CNAME chain
	// the new host comes from. It is empty for an ordinary request.
	originalHost string
}

// NewRequest derives the values rules are matched against from req. Call it
// before any rule changes req, and don't change req while the result is in use.
func NewRequest(req *http.Request) Request {
	var query url.Values
	if req.URL.RawQuery != "" {
		query = req.URL.Query()
	}
	return Request{Request: req, domainHosts: parseDomainHosts(req), Query: query}
}

// WithHost returns a copy of r for matching rules against name, a CNAME target in the
// chain of r's host. The copy is a third-party request to "scheme://name/", with no path
// or query, from the same page as r and with r's method and headers.
func (r Request) WithHost(name string) Request {
	r.originalHost = r.URL.Hostname()
	// A struct copy, not Clone: Clone would deep-copy the headers, which no rule changes
	// while matching.
	req := *r.Request
	req.URL = &url.URL{Scheme: r.URL.Scheme, Host: name, Path: "/"}
	req.Host = name
	// In proxyHTTP it holds the original URL.
	req.RequestURI = ""
	r.Request = &req
	r.Query = nil
	r.thirdParty = true
	return r
}

type domainHost struct {
	name string
	// label is the label before name's public suffix, such as "example" for
	// www.example.co.uk. It is empty if there is no such label.
	label string
}

func parseDomainHosts(req *http.Request) []domainHost {
	referer := req.Header.Get("Referer")
	// Without this fallback, domain=~example.com would apply to example.com when it is opened
	// directly, and to its own requests when it withholds the Referer.
	if referer == "" {
		return []domainHost{newDomainHost(req.URL.Hostname())}
	}
	u, err := url.Parse(referer)
	if err != nil {
		return nil
	}
	hosts := []domainHost{newDomainHost(u.Hostname())}
	// On a page load, filter lists use $domain both for the page being opened and for the
	// page that links to it. "$doc,removeparam=si,domain=youtu.be" is meant for youtu.be
	// links on any site, and "@@||kqzyfj.com^$domain=slickdeals.net" for links on
	// slickdeals.net.
	if req.Header.Get("Sec-Fetch-Dest") == "document" {
		hosts = append(hosts, newDomainHost(req.URL.Hostname()))
	}
	return hosts
}

func newDomainHost(name string) domainHost {
	eTLD1, err := publicsuffix.EffectiveTLDPlusOne(name)
	if err != nil {
		return domainHost{name: name}
	}
	label, _, _ := strings.Cut(eTLD1, ".")
	return domainHost{name: name, label: label}
}
