package filter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/irbis-sh/zen-desktop/internal/filterliststore"
	"github.com/irbis-sh/zen-desktop/internal/networkrules"
	"github.com/irbis-sh/zen-desktop/internal/networkrules/rule"
	"github.com/irbis-sh/zen-desktop/internal/process"
)

func TestAddURLThreadsCtxAndModeToEveryFetch(t *testing.T) {
	t.Parallel()

	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt":  {content: "||ads.example.com^\n! comment\n!#include extra.txt\n"},
		"https://example.com/extra.txt": {content: "||track.example.com^\n"},
	}}
	f, rules := newTestFilter(t, store)

	ctx := context.WithValue(context.Background(), ctxKey{}, "marker")
	outcome := f.AddURL(ctx, "https://example.com/list.txt", "test", true, filterliststore.ModePreferCache)

	if outcome != (Outcome{}) {
		t.Errorf("expected zero outcome, got %+v", outcome)
	}
	assertRules(t, rules.got(), "||ads.example.com^", "||track.example.com^")
	// The include's fetch must observe the same ctx and mode as the root's:
	// buildFilter's per-pass mode ladder and build deadline depend on it.
	for _, url := range []string{"https://example.com/list.txt", "https://example.com/extra.txt"} {
		rec := store.fetched(url)
		if rec.mode != filterliststore.ModePreferCache {
			t.Errorf("expected ModePreferCache threaded to Get(%q), got %v", url, rec.mode)
		}
		if rec.ctxVal != "marker" {
			t.Errorf("expected the caller's ctx threaded to Get(%q), got value %v", url, rec.ctxVal)
		}
	}
}

func TestMidBodyTruncationMarksTruncated(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
		want    []string
	}{
		// The scanner hands over the buffered partial line before surfacing
		// the error, so a fragment of a rule does get applied - part of why
		// Truncated must discard the whole structure, not just this list.
		{"MidLine", "||a.example.com^\n||partial", []string{"||a.example.com^", "||partial"}},
		{"AtLineBoundary", "||a.example.com^\n", []string{"||a.example.com^"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			readErr := errors.New("connection reset")
			store := &fakeStore{entries: map[string]listEntry{
				"https://example.com/list.txt": {content: c.content, readErr: readErr},
			}}
			f, rules := newTestFilter(t, store)

			outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

			if !outcome.Truncated {
				t.Error("expected Truncated")
			}
			if outcome.Failed {
				t.Error("unexpected Failed")
			}
			if !errors.Is(outcome.Err, readErr) {
				t.Errorf("expected Err to wrap the read error, got %v", outcome.Err)
			}
			assertRules(t, rules.got(), c.want...)
		})
	}
}

func TestOversizedLineIsNotTruncation(t *testing.T) {
	t.Parallel()

	content := "||before.example.com^\n" + strings.Repeat("a", maxRuleLength+1) + "\n||after.example.com^\n"
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {content: content},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	if outcome != (Outcome{}) {
		t.Errorf("expected zero outcome for a parser-side error, got %+v", outcome)
	}
	// bufio.ErrTooLong aborts the scan, so rules past the oversized line are
	// lost; refetching would lose them identically, hence no taint.
	assertRules(t, rules.got(), "||before.example.com^")
}

func TestLongLineWithinLimitParses(t *testing.T) {
	t.Parallel()

	// Over bufio.Scanner's 64 KiB default, under maxRuleLength: parses only
	// because AddURL raises the scanner's limit.
	longRule := "||" + strings.Repeat("a", 100*1024) + ".com^"
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {content: longRule + "\n"},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	if outcome != (Outcome{}) {
		t.Errorf("expected zero outcome, got %+v", outcome)
	}
	assertRules(t, rules.got(), longRule)
}

func TestOversizedLineDrainsStreamToEOF(t *testing.T) {
	t.Parallel()

	content := "||before.example.com^\n" + strings.Repeat("a", maxRuleLength+1) + "\n||after.example.com^\n"
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {content: content},
	}}
	f, _ := newTestFilter(t, store)

	f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	// The store caches a download only at a verified EOF: returning at the
	// oversized line would leave the list uncacheable, refetched in full at
	// every startup with no offline copy.
	if !store.reachedEOF("https://example.com/list.txt") {
		t.Error("expected the stream to be drained to EOF")
	}
}

func TestEmptyBodyMarksFailed(t *testing.T) {
	t.Parallel()

	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {readErr: filterliststore.ErrEmptyBody},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed {
		t.Error("expected Failed")
	}
	// Deterministic and rule-free: a rebuild would refetch the same emptiness,
	// so it must not read as truncation.
	if outcome.Truncated {
		t.Error("unexpected Truncated")
	}
	if !errors.Is(outcome.Err, filterliststore.ErrEmptyBody) {
		t.Errorf("expected Err to wrap ErrEmptyBody, got %v", outcome.Err)
	}
	assertRules(t, rules.got())
}

func TestListSizeCapIsNotTruncation(t *testing.T) {
	t.Parallel()

	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {content: "||before.example.com^\n", readErr: filterliststore.ErrListTooLarge},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	// Like an oversized line: the rules up to the cap were applied and a
	// refetch would break at the same byte, so no taint.
	if outcome != (Outcome{}) {
		t.Errorf("expected zero outcome for the deterministic size cap, got %+v", outcome)
	}
	assertRules(t, rules.got(), "||before.example.com^")
}

func TestRootFetchFailureMarksFailed(t *testing.T) {
	t.Parallel()

	getErr := errors.New("no network, no cache")
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/list.txt": {getErr: getErr},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/list.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed {
		t.Error("expected Failed")
	}
	if outcome.Truncated {
		t.Error("unexpected Truncated")
	}
	if !errors.Is(outcome.Err, getErr) {
		t.Errorf("expected Err to wrap the fetch error, got %v", outcome.Err)
	}
	assertRules(t, rules.got())
}

func TestEmptyURLFails(t *testing.T) {
	t.Parallel()

	f, _ := newTestFilter(t, &fakeStore{})

	outcome := f.AddURL(context.Background(), "", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed || outcome.Err == nil {
		t.Errorf("expected Failed with an error, got %+v", outcome)
	}
}

func TestUnparseableURLMarksFailed(t *testing.T) {
	t.Parallel()

	f, rules := newTestFilter(t, &fakeStore{})

	// Accepted by the frontend's WHATWG-based URL validation, rejected by
	// net/url for the invalid percent-escape.
	outcome := f.AddURL(context.Background(), "https://example.com/100%discount.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed || outcome.Err == nil {
		t.Errorf("expected Failed with an error, got %+v", outcome)
	}
	if outcome.Truncated {
		t.Error("unexpected Truncated")
	}
	assertRules(t, rules.got())
}

func TestUnresolvableIncludeMarksFailed(t *testing.T) {
	t.Parallel()

	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/root.txt": {content: "||root.example.com^\n!#include https://evil.example.org/x.txt\n"},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/root.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed || outcome.Err == nil {
		t.Errorf("expected Failed from the cross-origin include, got %+v", outcome)
	}
	assertRules(t, rules.got(), "||root.example.com^")
}

func TestIncludeDepthOverflowMarksFailed(t *testing.T) {
	t.Parallel()

	// A chain of includeMaxDepth+2 lists, each including the next: the last
	// one sits one level past the cap and must be dropped as Failed.
	entries := make(map[string]listEntry)
	for i := range includeMaxDepth + 2 {
		content := fmt.Sprintf("||l%d.example.com^\n", i)
		if i <= includeMaxDepth {
			content += fmt.Sprintf("!#include l%d.txt\n", i+1)
		}
		entries[fmt.Sprintf("https://example.com/l%d.txt", i)] = listEntry{content: content}
	}
	store := &fakeStore{entries: entries}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/l0.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed || outcome.Err == nil {
		t.Errorf("expected Failed from the depth overflow, got %+v", outcome)
	}
	got := rules.got()
	if !slices.Contains(got, fmt.Sprintf("||l%d.example.com^", includeMaxDepth)) {
		t.Errorf("expected the list at the depth cap to be applied, got %q", got)
	}
	if slices.Contains(got, fmt.Sprintf("||l%d.example.com^", includeMaxDepth+1)) {
		t.Errorf("expected the list past the depth cap to be dropped, got %q", got)
	}
}

func TestIncludeFailureLeavesSiblingsUnaffected(t *testing.T) {
	t.Parallel()

	getErr := errors.New("include unreachable")
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/root.txt":   {content: "||root.example.com^\n!#include broken.txt\n!#include good.txt\n"},
		"https://example.com/broken.txt": {getErr: getErr},
		"https://example.com/good.txt":   {content: "||good.example.com^\n"},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/root.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Failed {
		t.Error("expected Failed from the broken include")
	}
	if outcome.Truncated {
		t.Error("unexpected Truncated")
	}
	if !errors.Is(outcome.Err, getErr) {
		t.Errorf("expected Err to wrap the include's fetch error, got %v", outcome.Err)
	}
	assertRules(t, rules.got(), "||root.example.com^", "||good.example.com^")
}

func TestIncludeTruncationTaintsOutcome(t *testing.T) {
	t.Parallel()

	readErr := errors.New("connection reset")
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/root.txt":  {content: "||root.example.com^\n!#include child.txt\n"},
		"https://example.com/child.txt": {content: "||child.example.com^\n", readErr: readErr},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/root.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.Truncated {
		t.Error("expected Truncated from the broken include stream")
	}
	if outcome.Failed {
		t.Error("unexpected Failed")
	}
	if !errors.Is(outcome.Err, readErr) {
		t.Errorf("expected Err to wrap the read error, got %v", outcome.Err)
	}
	assertRules(t, rules.got(), "||root.example.com^", "||child.example.com^")
}

func TestStaleServeReported(t *testing.T) {
	t.Parallel()

	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/root.txt":  {content: "||root.example.com^\n!#include child.txt\n"},
		"https://example.com/child.txt": {content: "||child.example.com^\n", src: filterliststore.SourceStaleCache},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/root.txt", "test", true, filterliststore.ModeDefault)

	if !outcome.ServedStale {
		t.Error("expected ServedStale from the stale include")
	}
	if outcome.Truncated || outcome.Failed || outcome.Err != nil {
		t.Errorf("expected an otherwise clean outcome, got %+v", outcome)
	}
	assertRules(t, rules.got(), "||root.example.com^", "||child.example.com^")
}

func TestOutcomeMerge(t *testing.T) {
	t.Parallel()

	errA, errB := errors.New("a"), errors.New("b")
	merged := Outcome{Truncated: true, Err: errA}.Merge(Outcome{ServedStale: true, Err: errB})

	if !merged.Truncated || !merged.ServedStale || merged.Failed {
		t.Errorf("expected flags ORed, got %+v", merged)
	}
	if !errors.Is(merged.Err, errA) || !errors.Is(merged.Err, errB) {
		t.Errorf("expected both errors retained, got %v", merged.Err)
	}
}

func TestDuplicateNetworkRuleAcrossListsParsedOnce(t *testing.T) {
	t.Parallel()

	f, rules := newTestFilter(t, &fakeStore{})

	// Differing trust mirrors the default config, where EasyList is
	// untrusted and AdGuard Base, which embeds it, is trusted.
	if err := f.AddReader(strings.NewReader("||shared.example.com^\n||a.example.com^\n"), "a", false); err != nil {
		t.Fatalf("AddReader a: %v", err)
	}
	if err := f.AddReader(strings.NewReader("||shared.example.com^\n||b.example.com^\n"), "b", true); err != nil {
		t.Fatalf("AddReader b: %v", err)
	}

	assertRules(t, rules.got(), "||shared.example.com^", "||a.example.com^", "||b.example.com^")
}

func TestLineAfterFinalizeIsAccepted(t *testing.T) {
	t.Parallel()

	f, rules := newTestFilter(t, &fakeStore{})

	if err := f.AddReader(strings.NewReader("||ads.example.com^\n"), "list", false); err != nil {
		t.Fatalf("AddReader before Finalize: %v", err)
	}
	f.Finalize()
	if err := f.AddReader(strings.NewReader("||ads.example.com^\n"), "list", false); err != nil {
		t.Fatalf("AddReader after Finalize: %v", err)
	}

	assertRules(t, rules.got(), "||ads.example.com^", "||ads.example.com^")
}

func TestTrustedDuplicateNotShadowedByUntrusted(t *testing.T) {
	t.Parallel()

	injector := &recordingInjector{}
	f, err := NewFilter(&fakeNetworkRules{}, injector, &fakeStore{}, fakeObserver{}, fakeWhitelist{})
	if err != nil {
		t.Fatalf("NewFilter: %v", err)
	}

	const line = "example.com#%#//scriptlet('set-constant', 'ads', 'false')"
	if err := f.AddReader(strings.NewReader(line), "untrusted", false); err != nil {
		t.Fatalf("AddReader untrusted: %v", err)
	}
	// Trust decides whether scriptlets run, so the trusted copy must still
	// reach the injector: dedupe applies to network rules only.
	if err := f.AddReader(strings.NewReader(line), "trusted", true); err != nil {
		t.Fatalf("AddReader trusted: %v", err)
	}

	want := []injectedRule{{line, false}, {line, true}}
	if got := injector.got(); !slices.Equal(got, want) {
		t.Errorf("injected rules mismatch:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestAddURLAppliesDirectives(t *testing.T) {
	t.Parallel()

	// skipped.txt has no entry: fetching it would mark the outcome Failed.
	store := &fakeStore{entries: map[string]listEntry{
		"https://example.com/root.txt": {content: "!#if ext_abp\n!#include skipped.txt\n!#else\n!#include kept.txt\n!#endif\n||after.example.com^\n"},
		"https://example.com/kept.txt": {content: "||kept.example.com^\n!#if ext_abp\n"},
	}}
	f, rules := newTestFilter(t, store)

	outcome := f.AddURL(context.Background(), "https://example.com/root.txt", "test", true, filterliststore.ModeDefault)

	if outcome != (Outcome{}) {
		t.Errorf("expected zero outcome, got %+v", outcome)
	}
	// kept.txt ends inside a false block, which must not leak into the
	// root list: "||after.example.com^" still applies.
	assertRules(t, rules.got(), "||kept.example.com^", "||after.example.com^")
}

func TestAddReaderAppliesDirectives(t *testing.T) {
	t.Parallel()

	f, rules := newTestFilter(t, &fakeStore{})

	if err := f.AddReader(strings.NewReader("!#if ext_abp\n||off.example.com^\n!#endif\n||on.example.com^\n"), "my rules", true); err != nil {
		t.Fatalf("AddReader: %v", err)
	}

	assertRules(t, rules.got(), "||on.example.com^")
}

func TestHandleCNAMEsSkipsWithoutLookup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		headers http.Header
	}{
		{name: "page load", url: "https://sstats.adobe.com/b/ss/x", headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}}},
		{name: "page load over plain HTTP", url: "http://sstats.adobe.com/b/ss/x", headers: http.Header{"Accept": {pageAccept}}},
		{name: "same-origin", url: "https://sstats.adobe.com/b/ss/x", headers: http.Header{"Sec-Fetch-Dest": {"image"}, "Sec-Fetch-Site": {"same-origin"}}},
		{name: "Referer on the request's host", url: "https://sstats.adobe.com/b/ss/x", headers: http.Header{"Referer": {"https://SSTATS.adobe.com:443/page"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, obs := newCNAMETestFilter(t)
			req := newCNAMETestRequest(tt.url, tt.headers)
			var calls int
			cnames := func() []string {
				calls++
				return []string{"adobe.com.ssl.d1.sc.omtrdc.net"}
			}

			if res := f.HandleCNAMEs(req, cnames, process.Info{}); res != nil {
				t.Errorf("HandleCNAMEs = %d response, want nil", res.StatusCode)
			}
			if calls != 0 || len(obs.got()) != 0 {
				t.Errorf("cnames called %d times and observer %d, want 0 each", calls, len(obs.got()))
			}
		})
	}
}

func TestHandleCNAMEsChecksOtherRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		headers http.Header
	}{
		{name: "any type over plain HTTP", url: "http://sstats.adobe.com/", headers: http.Header{"Accept": {"*/*"}}},
		{name: "image over plain HTTP", url: "http://sstats.adobe.com/", headers: http.Header{"Accept": {"image/avif,image/webp,*/*;q=0.8"}}},
		{name: "no Accept over plain HTTP", url: "http://sstats.adobe.com/", headers: http.Header{}},
		// Browsers send Fetch Metadata to a loopback site over plain HTTP. Without
		// Sec-Fetch-Mode, fetchmeta.IsLikelyUserNavigation wouldn't accept the frames, and
		// these cases wouldn't catch its use in HandleCNAMEs.
		{name: "frame over plain HTTP", url: "http://sstats.adobe.com/", headers: http.Header{"Accept": {pageAccept}, "Sec-Fetch-Dest": {"iframe"}, "Sec-Fetch-Mode": {"navigate"}}},
		{name: "frame", url: "https://sstats.adobe.com/", headers: http.Header{"Accept": {pageAccept}, "Sec-Fetch-Dest": {"iframe"}, "Sec-Fetch-Mode": {"navigate"}}},
		{name: "HTML without Fetch Metadata", url: "https://sstats.adobe.com/", headers: http.Header{"Accept": {pageAccept}}},
		{name: "fetch of HTML", url: "https://sstats.adobe.com/", headers: http.Header{"Accept": {"text/html"}, "Sec-Fetch-Dest": {"empty"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, _ := newCNAMETestFilter(t, `||omtrdc.net^`)
			req := newCNAMETestRequest(tt.url, tt.headers)

			res := f.HandleCNAMEs(req, func() []string { return []string{"adobe.com.ssl.d1.sc.omtrdc.net"} }, process.Info{})
			if res == nil || res.StatusCode != http.StatusForbidden {
				t.Errorf("HandleCNAMEs = %+v, want a 403", res)
			}
		})
	}
}

func TestHandleCNAMEsMatchesOnlyForeignTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		url       string
		target    string
		wantBlock bool
	}{
		{name: "foreign target", url: "https://sstats.adobe.com/", target: "x.omtrdc.net", wantBlock: true},
		{name: "target on the host's domain", url: "https://sstats.adobe.com/", target: "metrics.adobe.com"},
		{name: "target on the domain of a host with upper case and a trailing dot", url: "https://SSTATS.Adobe.com./", target: "metrics.adobe.com"},
		{name: "target that is a public suffix", url: "https://sstats.adobe.com/", target: "github.io", wantBlock: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, _ := newCNAMETestFilter(t, `||omtrdc.net^`, `||metrics.adobe.com^`, `||github.io^`)
			req := newCNAMETestRequest(tt.url, http.Header{"Sec-Fetch-Dest": {"image"}})

			res := f.HandleCNAMEs(req, func() []string { return []string{tt.target} }, process.Info{})
			if (res != nil) != tt.wantBlock {
				t.Errorf("HandleCNAMEs blocked = %v, want %v", res != nil, tt.wantBlock)
			}
		})
	}
}

func TestHandleCNAMEsReportsBlock(t *testing.T) {
	t.Parallel()

	f, obs := newCNAMETestFilter(t, `||omtrdc.net^`)
	const rawURL = "https://sstats.adobe.com/b/ss/x?a=1"
	req := newCNAMETestRequest(rawURL, http.Header{"Sec-Fetch-Dest": {"image"}, "Referer": {"https://www.adobe.com/"}})
	chain := []string{"adobe.com.ssl.d1.sc.omtrdc.net"}

	res := f.HandleCNAMEs(req, func() []string { return chain }, process.Info{})

	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("HandleCNAMEs = %+v, want a 403", res)
	}
	want := []cnameBlock{{url: rawURL, cname: chain[0], referer: "https://www.adobe.com/", rule: `||omtrdc.net^`}}
	if got := obs.got(); !slices.Equal(got, want) {
		t.Errorf("observer got %+v, want %+v", got, want)
	}
}

func TestHandleCNAMEsWithoutMatch(t *testing.T) {
	t.Parallel()

	f, obs := newCNAMETestFilter(t, `||omtrdc.net^`)
	req := newCNAMETestRequest("https://sstats.adobe.com/", http.Header{"Sec-Fetch-Dest": {"image"}})

	if res := f.HandleCNAMEs(req, func() []string { return []string{"cdn.example.net"} }, process.Info{}); res != nil {
		t.Errorf("HandleCNAMEs = %d response, want nil", res.StatusCode)
	}
	if len(obs.got()) != 0 {
		t.Errorf("observer got %+v, want nothing", obs.got())
	}
}

func TestHandleRequestRedirectsOnlyPageLoads(t *testing.T) {
	t.Parallel()

	const (
		rawURL   = "https://cdn.example.com/video?id=1&btag=x"
		cleanURL = "https://cdn.example.com/video?id=1"
	)
	tests := []struct {
		name         string
		method       string
		headers      http.Header
		wantRedirect bool
	}{
		{name: "page load", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}}, wantRedirect: true},
		{name: "form submission", method: http.MethodPost, headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}, "Origin": {"https://www.example.com"}}, wantRedirect: true},
		{name: "frame", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"iframe"}, "Sec-Fetch-Mode": {"navigate"}}, wantRedirect: true},
		{name: "page load passed on by a service worker", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"navigate"}}, wantRedirect: true},
		{name: "page load passed on by a service worker in Firefox", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"same-origin"}}, wantRedirect: true},
		{name: "same-origin fetch", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"cors"}, "Sec-Fetch-Site": {"same-origin"}}},
		{name: "worker script", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"worker"}, "Sec-Fetch-Mode": {"same-origin"}}},
		{name: "fetch with credentials", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"cors"}, "Origin": {"https://www.example.com"}}},
		{name: "preflight", method: http.MethodOptions, headers: http.Header{"Sec-Fetch-Mode": {"cors"}, "Origin": {"https://www.example.com"}, "Access-Control-Request-Method": {"PUT"}}},
		{name: "WebSocket handshake", method: http.MethodGet, headers: http.Header{"Sec-Fetch-Dest": {"websocket"}, "Sec-Fetch-Mode": {"websocket"}, "Connection": {"Upgrade"}, "Upgrade": {"websocket"}}},
		{name: "no Fetch Metadata", method: http.MethodGet, headers: http.Header{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			nr := networkrules.New()
			if _, err := nr.ParseRule("$removeparam=btag", nil); err != nil {
				t.Fatalf("ParseRule: %v", err)
			}
			obs := &requestObserver{}
			f, err := NewFilter(nr, fakeInjector{}, &fakeStore{}, obs, fakeWhitelist{})
			if err != nil {
				t.Fatalf("NewFilter: %v", err)
			}
			req := httptest.NewRequest(tt.method, rawURL, nil)
			req.Header = tt.headers

			res, err := f.HandleRequest(req, process.Info{})
			if err != nil {
				t.Fatalf("HandleRequest: %v", err)
			}

			wantEvent := requestEvent{kind: "modify", url: rawURL}
			if tt.wantRedirect {
				wantEvent = requestEvent{kind: "redirect", url: rawURL, to: cleanURL}
				if res == nil || res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != cleanURL {
					t.Fatalf("HandleRequest = %+v, want a 307 to %s", res, cleanURL)
				}
				for name := range res.Header {
					if strings.HasPrefix(name, "Access-Control-") {
						t.Errorf("redirect has header %s, want no CORS headers", name)
					}
				}
			} else {
				if res != nil {
					t.Errorf("HandleRequest = %d response, want nil", res.StatusCode)
				}
				if got := req.URL.String(); got != cleanURL {
					t.Errorf("forwarded URL = %s, want %s", got, cleanURL)
				}
			}
			if want := []requestEvent{wantEvent}; !slices.Equal(obs.events, want) {
				t.Errorf("observer got %+v, want %+v", obs.events, want)
			}
		})
	}
}

func TestIsDocumentNavigation(t *testing.T) {
	t.Parallel()

	const html = "text/html; charset=utf-8"
	tests := []struct {
		name        string
		url         string
		headers     http.Header
		contentType string
		want        bool
	}{
		{name: "page load", headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: html, want: true},
		{name: "frame", headers: http.Header{"Sec-Fetch-Dest": {"iframe"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: html, want: true},
		{name: "page load passed on by a service worker", headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: html, want: true},
		{name: "page load passed on by a service worker in Firefox", headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"same-origin"}}, contentType: html, want: true},
		{name: "htmx request", headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"cors"}, "Sec-Fetch-Site": {"same-origin"}, "Hx-Request": {"true"}}, contentType: html},
		{name: "Turbo Drive visit", headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"cors"}, "Sec-Fetch-Site": {"same-origin"}, "Accept": {"text/vnd.turbo-stream.html, text/html, application/xhtml+xml"}}, contentType: html},
		{name: "worker script", headers: http.Header{"Sec-Fetch-Dest": {"worker"}, "Sec-Fetch-Mode": {"same-origin"}}, contentType: html},
		{name: "page load passed on by a service worker, not HTML", headers: http.Header{"Sec-Fetch-Dest": {"empty"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: "application/json"},
		{name: "page load, not HTML", headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: "application/pdf"},
		{name: "page load, malformed Content-Type", headers: http.Header{"Sec-Fetch-Dest": {"document"}, "Sec-Fetch-Mode": {"navigate"}}, contentType: "text/html; ;"},
		{name: "no Fetch Metadata over HTTPS", headers: http.Header{}, contentType: html},
		{name: "no Fetch Metadata over plain HTTP", url: "http://www.example.com/", headers: http.Header{}, contentType: html, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			url := tt.url
			if url == "" {
				url = "https://www.example.com/"
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req.Header = tt.headers
			res := &http.Response{Header: http.Header{"Content-Type": {tt.contentType}}}

			if got := isDocumentNavigation(req, res); got != tt.want {
				t.Errorf("isDocumentNavigation() = %v, want %v", got, tt.want)
			}
		})
	}
}

func newTestFilter(t *testing.T, store *fakeStore) (*Filter, *fakeNetworkRules) {
	t.Helper()
	rules := &fakeNetworkRules{}
	f, err := NewFilter(rules, fakeInjector{}, store, fakeObserver{}, fakeWhitelist{})
	if err != nil {
		t.Fatalf("NewFilter: %v", err)
	}
	return f, rules
}

// assertRules compares as sets: includes are parsed on their own goroutines,
// so arrival order is not deterministic.
func assertRules(t *testing.T, got []string, want ...string) {
	t.Helper()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("rules mismatch:\ngot  %q\nwant %q", got, want)
	}
}

type listEntry struct {
	content string
	getErr  error                  // returned from Get instead of a reader
	readErr error                  // returned by the reader after content, in place of EOF
	src     filterliststore.Source // defaults to SourceNetwork
}

// ctxKey marks the caller's context so fetches can prove they received it.
type ctxKey struct{}

// fetchRecord captures what one Get call observed.
type fetchRecord struct {
	mode   filterliststore.FetchMode
	ctxVal any // the value under ctxKey in the received ctx
}

// fakeStore's entries are fixed at construction and only read afterwards;
// mu guards just the per-URL fetch and EOF records.
type fakeStore struct {
	entries map[string]listEntry

	mu      sync.Mutex
	fetches map[string]fetchRecord
	eofs    map[string]bool
}

func (s *fakeStore) fetched(url string) fetchRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetches[url]
}

// reachedEOF reports whether the reader served for url was consumed to EOF -
// the fake's stand-in for the store's "verified download, cached" condition.
func (s *fakeStore) reachedEOF(url string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.eofs[url]
}

func (s *fakeStore) Get(ctx context.Context, url string, mode filterliststore.FetchMode) (io.ReadCloser, filterliststore.Source, error) {
	s.mu.Lock()
	if s.fetches == nil {
		s.fetches = make(map[string]fetchRecord)
	}
	s.fetches[url] = fetchRecord{mode: mode, ctxVal: ctx.Value(ctxKey{})}
	s.mu.Unlock()

	e, ok := s.entries[url]
	if !ok {
		return nil, filterliststore.SourceUnknown, fmt.Errorf("no fake entry for %q", url)
	}
	if e.getErr != nil {
		return nil, filterliststore.SourceUnknown, e.getErr
	}
	src := e.src
	if src == filterliststore.SourceUnknown {
		src = filterliststore.SourceNetwork
	}
	r := io.Reader(strings.NewReader(e.content))
	if e.readErr != nil {
		r = io.MultiReader(r, iotest.ErrReader(e.readErr))
	}
	r = &eofTracker{Reader: r, onEOF: func() {
		s.mu.Lock()
		if s.eofs == nil {
			s.eofs = make(map[string]bool)
		}
		s.eofs[url] = true
		s.mu.Unlock()
	}}
	return io.NopCloser(r), src, nil
}

// eofTracker invokes onEOF when the wrapped reader reports io.EOF.
type eofTracker struct {
	io.Reader
	onEOF func()
}

func (r *eofTracker) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		r.onEOF()
	}
	return n, err
}

type fakeNetworkRules struct {
	mu    sync.Mutex
	rules []string
}

func (n *fakeNetworkRules) ParseRule(rule string, _ *string) (bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.rules = append(n.rules, rule)
	return false, nil
}

func (n *fakeNetworkRules) got() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.rules)
}

func (n *fakeNetworkRules) ModifyReq(*http.Request) ([]rule.Rule, bool, string) {
	return nil, false, ""
}
func (n *fakeNetworkRules) ModifyRes(*http.Request, *http.Response) ([]rule.Rule, error) {
	return nil, nil
}
func (n *fakeNetworkRules) MatchCNAMEs(*http.Request, []string) (string, rule.Rule, bool) {
	return "", rule.Rule{}, false
}
func (n *fakeNetworkRules) CreateBlockResponse(*http.Request) *http.Response { return nil }
func (n *fakeNetworkRules) CreateRedirectResponse(*http.Request, string) *http.Response {
	return nil
}
func (n *fakeNetworkRules) CreateBlockPageResponse(*http.Request, []rule.Rule, int) (*http.Response, error) {
	return nil, nil
}
func (n *fakeNetworkRules) Compact() {}

type fakeInjector struct{}

func (fakeInjector) AddRule(string, bool) (bool, error)         { return false, nil }
func (fakeInjector) Inject(*http.Request, *http.Response) error { return nil }

type injectedRule struct {
	rule    string
	trusted bool
}

// recordingInjector claims every rule, so none reach the network rules.
type recordingInjector struct {
	mu    sync.Mutex
	rules []injectedRule
}

func (i *recordingInjector) AddRule(rule string, trusted bool) (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.rules = append(i.rules, injectedRule{rule, trusted})
	return true, nil
}

func (i *recordingInjector) got() []injectedRule {
	i.mu.Lock()
	defer i.mu.Unlock()
	return slices.Clone(i.rules)
}

func (*recordingInjector) Inject(*http.Request, *http.Response) error { return nil }

type fakeObserver struct{}

func (fakeObserver) OnFilterBlock(string, string, string, []rule.Rule, process.Info)            {}
func (fakeObserver) OnFilterRedirect(string, string, string, string, []rule.Rule, process.Info) {}
func (fakeObserver) OnFilterModify(string, string, string, []rule.Rule, process.Info)           {}
func (fakeObserver) OnFilterBlockCNAME(string, string, string, string, []rule.Rule, process.Info) {
}

type fakeWhitelist struct{}

func (fakeWhitelist) GetPort() int { return 0 }

// pageAccept is the Accept header a browser sends with a page load.
const pageAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

// newCNAMETestFilter returns a filter with real network rules holding rules, and the
// observer it reports CNAME blocks to.
func newCNAMETestFilter(t *testing.T, rules ...string) (*Filter, *cnameObserver) {
	t.Helper()

	nr := networkrules.New()
	for _, r := range rules {
		if _, err := nr.ParseRule(r, nil); err != nil {
			t.Fatal(err)
		}
	}
	obs := &cnameObserver{}
	f, err := NewFilter(nr, fakeInjector{}, &fakeStore{}, obs, fakeWhitelist{})
	if err != nil {
		t.Fatal(err)
	}
	return f, obs
}

func newCNAMETestRequest(rawURL string, headers http.Header) *http.Request {
	req := httptest.NewRequest(http.MethodGet, rawURL, nil)
	req.Header = headers
	return req
}

type cnameBlock struct {
	url, cname, referer, rule string
}

// cnameObserver records the CNAME blocks it is told about.
type cnameObserver struct {
	fakeObserver

	mu     sync.Mutex
	blocks []cnameBlock
}

func (o *cnameObserver) OnFilterBlockCNAME(_, url, cname, referer string, rules []rule.Rule, _ process.Info) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.blocks = append(o.blocks, cnameBlock{url: url, cname: cname, referer: referer, rule: rules[0].RawRule})
}

func (o *cnameObserver) got() []cnameBlock {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.blocks)
}

type requestEvent struct {
	kind, url, to string
}

// requestObserver records the redirects and in-place modifications it is told about.
// Each test gives a filter its own observer and calls the filter from one goroutine, so
// it needs no lock.
type requestObserver struct {
	fakeObserver

	events []requestEvent
}

func (o *requestObserver) OnFilterRedirect(_, url, to, _ string, _ []rule.Rule, _ process.Info) {
	o.events = append(o.events, requestEvent{kind: "redirect", url: url, to: to})
}

func (o *requestObserver) OnFilterModify(_, url, _ string, _ []rule.Rule, _ process.Info) {
	o.events = append(o.events, requestEvent{kind: "modify", url: url})
}
