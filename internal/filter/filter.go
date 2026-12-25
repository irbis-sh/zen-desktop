package filter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/irbis-sh/zen-desktop/internal/fetchmeta"
	"github.com/irbis-sh/zen-desktop/internal/filterliststore"
	"github.com/irbis-sh/zen-desktop/internal/networkrules/rule"
	"github.com/irbis-sh/zen-desktop/internal/process"
	"github.com/irbis-sh/zen-desktop/internal/redacted"
	"golang.org/x/net/publicsuffix"
)

// filterActionObserver observes filter events.
type filterActionObserver interface {
	OnFilterBlock(method, url, referer string, rules []rule.Rule, processInfo process.Info)
	OnFilterRedirect(method, url, to, referer string, rules []rule.Rule, processInfo process.Info)
	OnFilterModify(method, url, referer string, rules []rule.Rule, processInfo process.Info)
	// OnFilterBlockCNAME reports a block by a rule for cname, a CNAME target in the chain
	// of url's host.
	OnFilterBlockCNAME(method, url, cname, referer string, rules []rule.Rule, processInfo process.Info)
}

type filterListStore interface {
	Get(ctx context.Context, url string, mode filterliststore.FetchMode) (io.ReadCloser, filterliststore.Source, error)
}

type networkRules interface {
	ParseRule(rule string, filterName *string) (isException bool, err error)
	ModifyReq(req *http.Request) (appliedRules []rule.Rule, shouldBlock bool, newURL string)
	ModifyRes(req *http.Request, res *http.Response) ([]rule.Rule, error)
	MatchCNAMEs(req *http.Request, names []string) (name string, r rule.Rule, ok bool)
	CreateBlockResponse(req *http.Request) *http.Response
	CreateRedirectResponse(req *http.Request, to string) *http.Response
	CreateBlockPageResponse(req *http.Request, appliedRules []rule.Rule, whitelistPort int) (*http.Response, error)
	Compact()
}

// documentInjector handles non-network rules and HTML injection.
type documentInjector interface {
	AddRule(rule string, filterListTrusted bool) (handled bool, err error)
	Inject(*http.Request, *http.Response) error
}

type whitelistSrv interface {
	GetPort() int
}

// Filter is capable of parsing Adblock-style filter lists and hosts rules and matching URLs against them.
//
// Safe for concurrent use.
type Filter struct {
	networkRules    networkRules
	injector        documentInjector
	filterListStore filterListStore
	actionObserver  filterActionObserver
	whitelistSrv    whitelistSrv

	// seenRules holds hashes of the network rules parsed so far, so a rule
	// supplied by several lists (AdGuard Base embeds EasyList) is parsed and
	// stored once. Finalize sets it to nil, which frees it and turns dedupe
	// off. seenMu guards it because lists load on parallel goroutines.
	seenMu    sync.Mutex
	seenSeed  maphash.Seed
	seenRules map[uint64]struct{}
}

var (
	// ignoreLineRegex matches comments and [Adblock Plus 2.0]-style headers.
	ignoreLineRegex = regexp.MustCompile(`^(?:!|\[|#[^#%@$])`)
)

// NewFilter creates and initializes a new filter.
func NewFilter(networkRules networkRules, injector documentInjector, filterListStore filterListStore, actionObserver filterActionObserver, whitelistSrv whitelistSrv) (*Filter, error) {
	if actionObserver == nil {
		return nil, errors.New("actionObserver is nil")
	}
	if networkRules == nil {
		return nil, errors.New("networkRules is nil")
	}
	if injector == nil {
		return nil, errors.New("injector is nil")
	}
	if filterListStore == nil {
		return nil, errors.New("filterListStore is nil")
	}
	if whitelistSrv == nil {
		return nil, errors.New("whitelistSrv is nil")
	}

	f := &Filter{
		networkRules:    networkRules,
		injector:        injector,
		actionObserver:  actionObserver,
		whitelistSrv:    whitelistSrv,
		filterListStore: filterListStore,
		seenSeed:        maphash.MakeSeed(),
		seenRules:       make(map[uint64]struct{}),
	}

	return f, nil
}

const includeMaxDepth = 20

// maxRuleLength caps the scanner's token size when parsing filter lists.
// Real rules top out in the tens of KB (scriptlet injections with inlined
// code); a line past 1 MiB is malformed content, not a rule.
const maxRuleLength = 1 << 20

// Outcome reports how adding a filter list went. The zero value means every
// stream was fetched and parsed to EOF.
type Outcome struct {
	// Truncated reports that the root list or one of its includes broke
	// mid-body: the filter holds the rules that arrived before the break,
	// so the list is partially applied. Refetching may succeed.
	Truncated bool

	// Failed reports that a stream could not be obtained at all. When it is
	// the root list, no rules were applied; when it is an include, the rest
	// of the list is applied without that include's rules.
	Failed bool

	// ServedStale reports that at least one stream was served from an
	// expired cache copy.
	ServedStale bool

	// Err carries the failures behind the flags, aggregated across streams.
	Err error
}

// Merge combines two outcomes: flags are ORed, errors accumulated.
func (o Outcome) Merge(other Outcome) Outcome {
	return Outcome{
		Truncated:   o.Truncated || other.Truncated,
		Failed:      o.Failed || other.Failed,
		ServedStale: o.ServedStale || other.ServedStale,
		Err:         errors.Join(o.Err, other.Err),
	}
}

// AddURL fetches a filter list from a URL, expands !#include directives, and adds rules to the filter.
// ctx and mode are threaded to every fetch, includes included.
func (f *Filter) AddURL(ctx context.Context, listURL string, listName string, listTrusted bool, mode filterliststore.FetchMode) Outcome {
	if listURL == "" {
		return Outcome{Failed: true, Err: errors.New("url is empty")}
	}

	var ruleCount, exceptionCount int
	var countsMu sync.Mutex

	addRuleLine := func(line string) {
		if len(line) == 0 || ignoreLineRegex.MatchString(line) {
			return
		}
		if isException, err := f.addRule(line, &listName, listTrusted); err != nil { // nolint:revive
			// log.Printf("error adding rule: %v", err)
		} else {
			countsMu.Lock()
			if isException {
				exceptionCount++
			} else {
				ruleCount++
			}
			countsMu.Unlock()
		}
	}

	visited := make(map[string]struct{})
	var visitedMu sync.Mutex

	// Every stream's outcome funnels into one collector: parseURL goroutines
	// never wait on each other (see the include invariant below), so a
	// mutex-guarded merge is the only join point besides the WaitGroup.
	var outcome Outcome
	var outcomeMu sync.Mutex
	record := func(o Outcome) {
		outcomeMu.Lock()
		outcome = outcome.Merge(o)
		outcomeMu.Unlock()
	}

	var wg sync.WaitGroup
	var parseURL func(currentURL string, depth int)

	parseURL = func(currentURL string, depth int) {
		defer wg.Done()
		if depth > includeMaxDepth {
			log.Printf("filter: max depth %d exceeded when adding %q", includeMaxDepth, currentURL)
			record(Outcome{Failed: true, Err: fmt.Errorf("max include depth %d exceeded at %q", includeMaxDepth, currentURL)})
			return
		}

		base, err := url.Parse(currentURL)
		if err != nil {
			log.Printf("filter: error parsing url %q: %v", currentURL, err)
			record(Outcome{Failed: true, Err: fmt.Errorf("parse url %q: %w", currentURL, err)})
			return
		}

		visitedMu.Lock()
		if _, ok := visited[currentURL]; ok {
			visitedMu.Unlock()
			// Deduplication, not a loss: the first fetch supplies the rules,
			// so nothing is recorded in the outcome.
			log.Printf("filter: duplicate include %q skipped", currentURL)
			return
		}
		visited[currentURL] = struct{}{}
		visitedMu.Unlock()

		contents, src, err := f.filterListStore.Get(ctx, currentURL, mode)
		if err != nil {
			log.Printf("failed to get filter list %q from store: %v", currentURL, err)
			record(Outcome{Failed: true, Err: fmt.Errorf("get %q: %w", currentURL, err)})
			return
		}
		defer contents.Close()
		if src == filterliststore.SourceStaleCache {
			record(Outcome{ServedStale: true})
		}

		// Each stream tracks its own !#if blocks: includes are parsed on
		// their own goroutines, so shared state would depend on scheduling.
		// A block therefore can't span files.
		var dirs directives
		scanner := bufio.NewScanner(contents)
		scanner.Buffer(nil, maxRuleLength)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			// Before the !#include branch: an include in a false block must
			// not be fetched.
			skip, err := dirs.skip(line)
			if err != nil {
				log.Printf("filter: treating malformed !#if as false in %s (%q): %v", listName, currentURL, err)
			}
			if skip {
				continue
			}
			if after, ok := strings.CutPrefix(line, "!#include"); ok {
				includeURL, err := resolveInclude(base, after)
				if err != nil {
					log.Printf("filter: error resolving include: %v", err)
					record(Outcome{Failed: true, Err: fmt.Errorf("resolve include in %q: %w", currentURL, err)})
					continue
				}

				// Includes are parsed on their own goroutines and never
				// awaited here: this goroutine still holds its list's fetch
				// slot until the reader hits EOF or is closed, so blocking on
				// a descendant that may be queued for a slot would deadlock at
				// low fetch concurrency. The top-level WaitGroup is the only
				// join point.
				wg.Add(1)
				go parseURL(includeURL, depth+1)
				continue
			}

			addRuleLine(line)
		}
		if err := scanner.Err(); err != nil {
			switch {
			case errors.Is(err, bufio.ErrTooLong):
				// Parser-side and deterministic: a refetch would hit the same
				// oversized line again, so this must not read as truncation.
				log.Printf("filter: %q contains a line over %d bytes, skipping the rest of the list", currentURL, maxRuleLength)
				// Drain to a verified EOF so the download still gets cached:
				// abandoning here would refetch the list in full at every
				// startup and leave it with no offline copy. The store bounds
				// the drain with its size cap and stall watchdog; if it
				// breaks, the list is simply not cached, as before.
				_, _ = io.Copy(io.Discard, contents)
			case errors.Is(err, filterliststore.ErrEmptyBody):
				// A property of the response, not a broken stream: zero rules
				// were contributed, so there is nothing a rebuild could purge,
				// and a refetch would deliver the same emptiness.
				log.Printf("filter: %q served an empty body", currentURL)
				record(Outcome{Failed: true, Err: fmt.Errorf("read %q: %w", currentURL, err)})
			case errors.Is(err, filterliststore.ErrListTooLarge):
				// Deterministic like bufio.ErrTooLong: the rules up to the
				// size cap were applied and a refetch would break at the same
				// byte, so this must not read as truncation either.
				log.Printf("filter: %q exceeds the list size cap, skipping the rest of the list", currentURL)
			default:
				// Anything else came from the store's reader: the stream
				// broke mid-body and the rules parsed so far are an
				// incomplete list.
				log.Printf("filter: error scanning %q: %v", currentURL, err)
				record(Outcome{Truncated: true, Err: fmt.Errorf("read %q: %w", currentURL, err)})
			}
		} else if n := dirs.open(); n > 0 {
			// A false one hid every line after it, which would otherwise show
			// only as a low rule count.
			log.Printf("filter: %d !#if blocks left open in %s (%q)", n, listName, currentURL)
		}
	}

	wg.Add(1)
	go parseURL(listURL, 0)
	wg.Wait()

	log.Printf("filter: added %d rules, %d exceptions from %s", ruleCount, exceptionCount, listName)
	return outcome
}

// AddReader parses the rules from the given reader and adds them to the filter.
func (f *Filter) AddReader(listRules io.Reader, listName string, listTrusted bool) error {
	var ruleCount, exceptionCount int
	var dirs directives
	scanner := bufio.NewScanner(listRules)
	scanner.Buffer(nil, maxRuleLength)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		skip, err := dirs.skip(line)
		if err != nil {
			log.Printf("filter: treating malformed !#if as false in %s: %v", listName, err)
		}
		if skip || len(line) == 0 || ignoreLineRegex.MatchString(line) {
			continue
		}

		if isException, err := f.addRule(line, &listName, listTrusted); err != nil { // nolint:revive
			// log.Printf("error adding rule: %v", err)
		} else if isException {
			exceptionCount++
		} else {
			ruleCount++
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if n := dirs.open(); n > 0 {
		log.Printf("filter: %d !#if blocks left open in %s", n, listName)
	}

	log.Printf("filter: added %d rules, %d exceptions from %s", ruleCount, exceptionCount, listName)
	return nil
}

// addRule adds a new rule to the filter.
func (f *Filter) addRule(rule string, filterListName *string, filterListTrusted bool) (isException bool, err error) {
	if handled, err := f.injector.AddRule(rule, filterListTrusted); err != nil {
		return false, err
	} else if handled {
		return false, nil
	}

	// Dedupe only after the injector declines the line: network rules ignore
	// list trust, but the injector uses it to decide whether scriptlets run.
	// The first list to supply a rule keeps it, so the request log names that
	// list, and which one comes first varies between builds.
	if f.markSeen(rule) {
		return false, nil
	}

	isExceptionRule, err := f.networkRules.ParseRule(rule, filterListName)
	if err != nil {
		return false, fmt.Errorf("parse network rule: %w", err)
	}
	return isExceptionRule, nil
}

// markSeen records a network rule and reports whether it was recorded before.
//
// Only the 64-bit hash is stored, so a collision silently drops a rule. At
// ~700k lines the odds are about n^2/2^65, 1 in 75 million per build.
func (f *Filter) markSeen(rule string) bool {
	key := maphash.String(f.seenSeed, rule)

	f.seenMu.Lock()
	defer f.seenMu.Unlock()
	if f.seenRules == nil {
		return false
	}
	if _, ok := f.seenRules[key]; ok {
		return true
	}
	f.seenRules[key] = struct{}{}
	return false
}

// HandleRequest handles the given request by matching it against the filter rules.
// If the request should be blocked, it returns a response that blocks the request. If the request should be modified, it modifies it in-place.
// If a rule changes the URL of a page load, it returns a redirect to the new URL.
func (f *Filter) HandleRequest(req *http.Request, processInfo process.Info) (*http.Response, error) {
	initialURL := req.URL.String()

	appliedRules, shouldBlock, newURL := f.networkRules.ModifyReq(req)
	if shouldBlock {
		f.actionObserver.OnFilterBlock(req.Method, initialURL, req.Header.Get("Referer"), appliedRules, processInfo)

		if fetchmeta.IsUserNavigation(req) {
			port := f.whitelistSrv.GetPort()
			if port <= 0 {
				log.Printf("whitelist server not ready, falling back to simple block response for %q", redacted.Redacted(req.URL))
				return f.networkRules.CreateBlockResponse(req), nil
			}

			res, err := f.networkRules.CreateBlockPageResponse(req, appliedRules, f.whitelistSrv.GetPort())
			if err != nil {
				return nil, fmt.Errorf("create block page response: %v", err)
			}
			return res, nil
		}
		return f.networkRules.CreateBlockResponse(req), nil
	}

	// ModifyReq has already rewritten req.URL. Only a page load is redirected to the
	// new URL, so that the address bar and the page's own scripts don't see the removed
	// parameters. Any other request is forwarded with the new URL instead. Browsers
	// would reject a redirect we make up for several kinds of request: preflights and
	// WebSocket handshakes can't be redirected, fetches can opt out of redirects, and a
	// CORS request needs CORS headers on the redirect that match its credentials mode.
	// Forwarding works for all of them.
	//
	// When a service worker passes a page load on with fetch(event.request), Chrome and
	// Safari keep Sec-Fetch-Mode: navigate, but Firefox sends same-origin with
	// Sec-Fetch-Dest: empty. The worker hands our redirect to the browser, which then
	// loads the new URL. Fetches that page scripts make with mode: "same-origin" send
	// the same headers and get the redirect too. They follow it unless they opt out of
	// redirects: CORS doesn't apply to them, and the new URL has the same origin.
	// Ordinary same-origin fetches use mode "cors" and are forwarded.
	//
	// Over plain HTTP, browsers send Fetch Metadata only to loopback addresses, so other
	// plain-HTTP page loads keep their parameters in the address bar.
	isPageLoad := req.Header.Get("Sec-Fetch-Mode") == "navigate" || fetchmeta.IsServiceWorkerNavigation(req)
	if newURL != "" && isPageLoad {
		f.actionObserver.OnFilterRedirect(req.Method, initialURL, newURL, req.Header.Get("Referer"), appliedRules, processInfo)
		return f.networkRules.CreateRedirectResponse(req, newURL), nil
	}

	if len(appliedRules) > 0 {
		f.actionObserver.OnFilterModify(req.Method, initialURL, req.Header.Get("Referer"), appliedRules, processInfo)
	}

	return nil, nil
}

// HandleCNAMEs checks the CNAME chain of req's host, which cnames returns, against the
// blocking rules. It skips page loads and requests from the host's own pages without
// calling cnames, which can wait for a DNS lookup. If a rule matches, it reports the
// block to the observer and returns the response to send. Otherwise it returns nil.
func (f *Filter) HandleCNAMEs(req *http.Request, cnames func() []string, processInfo process.Info) *http.Response {
	// A site's own host can have a CNAME record, such as a blog on a hosting platform,
	// and a block would replace the page with a bare 403.
	dest := req.Header.Get("Sec-Fetch-Dest")
	if dest == "document" {
		return nil
	}
	// Over plain HTTP, browsers send Fetch Metadata only to loopback addresses. Without it,
	// a request for HTML is taken for a page load. Frames and prefetches pass too: a tracker
	// that gets through costs less than a page that doesn't. fetchmeta.IsLikelyUserNavigation
	// would also let frames with Fetch Metadata through, which must stay checked.
	if dest == "" && req.URL.Scheme == "http" && strings.Contains(req.Header.Get("Accept"), "text/html") {
		return nil
	}
	// A tracker can't hide behind the host that serves the page.
	if req.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return nil
	}
	if referer, err := url.Parse(req.Header.Get("Referer")); err == nil && strings.EqualFold(referer.Hostname(), req.URL.Hostname()) {
		return nil
	}

	host := strings.ToLower(strings.TrimSuffix(req.URL.Hostname(), "."))
	var foreign []string // a new slice, because the chain belongs to the resolver's cache
	for _, target := range cnames() {
		if !sameDomain(host, target) {
			foreign = append(foreign, target)
		}
	}
	if len(foreign) == 0 {
		return nil
	}

	target, r, ok := f.networkRules.MatchCNAMEs(req, foreign)
	if !ok {
		return nil
	}
	f.actionObserver.OnFilterBlockCNAME(req.Method, req.URL.String(), target, req.Header.Get("Referer"), []rule.Rule{r}, processInfo)
	return f.networkRules.CreateBlockResponse(req)
}

// sameDomain reports whether a and b have the same registrable domain. It is false if
// either has none, such as a public suffix.
func sameDomain(a, b string) bool {
	domainA, err := publicsuffix.EffectiveTLDPlusOne(a)
	if err != nil {
		return false
	}
	domainB, err := publicsuffix.EffectiveTLDPlusOne(b)
	return err == nil && domainA == domainB
}

// Finalize optimizes internal data structures after all filter lists have been loaded.
// This method should be called once after all AddURL/AddReader calls are complete and before
// the filter starts handling requests. Calling Finalize is not required for correctness,
// but improves memory usage and lookup performance.
//
// Rules added after Finalize are not deduplicated.
func (f *Filter) Finalize() {
	f.seenMu.Lock()
	f.seenRules = nil
	f.seenMu.Unlock()

	f.networkRules.Compact()
}

// HandleResponse handles the given response by matching it against the filter rules.
// If the response should be modified, it modifies it in-place.
//
// As of April 2024, there are no response-only rules that can block or redirect responses.
// For that reason, this method does not return a blocking or redirecting response itself.
func (f *Filter) HandleResponse(req *http.Request, res *http.Response, processInfo process.Info) error {
	if isDocumentNavigation(req, res) {
		if err := f.injector.Inject(req, res); err != nil {
			// This injection error is recoverable, so we log it and continue processing the response.
			log.Printf("error injecting assets for %q: %v", redacted.Redacted(req.URL), err)
		}
	}

	appliedRules, err := f.networkRules.ModifyRes(req, res)
	if err != nil {
		return fmt.Errorf("apply network rules: %v", err)
	}
	if len(appliedRules) > 0 {
		f.actionObserver.OnFilterModify(req.Method, req.URL.String(), req.Header.Get("Referer"), appliedRules, processInfo)
	}

	return nil
}

func isDocumentNavigation(req *http.Request, res *http.Response) bool {
	// Reference: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Sec-Fetch-Dest#directives
	// Note: Although not explicitly stated in the spec, Fetch Metadata Request Headers are only included in requests sent to HTTPS endpoints.
	if req.URL.Scheme == "https" {
		dest := req.Header.Get("Sec-Fetch-Dest")
		isPageLoad := dest == "document" || dest == "iframe" || fetchmeta.IsServiceWorkerNavigation(req)
		if !isPageLoad {
			return false
		}
	}

	contentType := res.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	if mediaType != "text/html" {
		return false
	}

	return true
}
