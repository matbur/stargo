package stargotest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/matbur/stargo"
)

const (
	defaultMaxPages       = 100
	defaultMaxRedirects   = 10
	defaultPageTimeout    = 5 * time.Second
	maxPageBody           = 8 << 20
	maxElementInProblem   = 160
	pageCheckRedirectStop = "page check: redirect limit reached"
)

var errPageRedirectLimit = errors.New(pageCheckRedirectStop)

// PageProblemKind identifies what a page check found.
type PageProblemKind string

const (
	// ProblemStatus is a response status outside the accepted range.
	ProblemStatus PageProblemKind = "status"
	// ProblemLink is a local link or resource whose target failed.
	ProblemLink PageProblemKind = "link"
	// ProblemDuplicateID is a repeated HTML id on one page.
	ProblemDuplicateID PageProblemKind = "duplicate-id"
	// ProblemRedirect is a redirect chain that hit the configured limit.
	ProblemRedirect PageProblemKind = "redirect"
	// ProblemFetch is a request that failed before a status was received.
	ProblemFetch PageProblemKind = "fetch"
	// ProblemLimit is the page bound stopping a larger crawl.
	ProblemLimit PageProblemKind = "limit"
)

// PageProblem is one defect found during a page check.
type PageProblem struct {
	// Kind identifies the problem category.
	Kind PageProblemKind
	// Page is the URL of the page where the problem was found.
	Page string
	// Element describes the link, resource, or id that caused the problem.
	Element string
	// Target is the resolved URL or id the problem concerns.
	Target string
	// Status is the response status when one was received.
	Status int
	// Detail carries a human-readable explanation.
	Detail string
}

// String formats the problem for a test failure.
func (p PageProblem) String() string {
	parts := []string{string(p.Kind), p.Page}
	if p.Target != "" {
		parts = append(parts, "target="+p.Target)
	}
	if p.Status != 0 {
		parts = append(parts, fmt.Sprintf("status=%d", p.Status))
	}
	if p.Element != "" {
		parts = append(parts, "element="+p.Element)
	}
	if p.Detail != "" {
		parts = append(parts, p.Detail)
	}
	return strings.Join(parts, " ")
}

// PageResult is one fetched page or resource.
type PageResult struct {
	// URL is the canonical URL that was checked.
	URL string
	// Status is the response status.
	Status int
}

// PageReport is the result of one page check.
type PageReport struct {
	// Pages lists the fetched URLs in visit order.
	Pages []PageResult
	// Problems lists every defect found.
	Problems []PageProblem
}

// OK reports whether the crawl found no problems.
func (r *PageReport) OK() bool {
	return r == nil || len(r.Problems) == 0
}

// Error returns every problem on its own line, or an empty string when OK.
func (r *PageReport) Error() string {
	if r == nil || len(r.Problems) == 0 {
		return ""
	}
	lines := make([]string, len(r.Problems))
	for i, problem := range r.Problems {
		lines[i] = "- " + problem.String()
	}
	return strings.Join(lines, "\n")
}

// Assert fails tb when the report has problems.
func (r *PageReport) Assert(tb TB) {
	tb.Helper()
	if r.OK() {
		return
	}
	tb.Fatalf("stargotest: page check found %d problems:\n%s", len(r.Problems), r.Error())
}

// PageChecker crawls pages and resources on one test server.
type PageChecker struct {
	tb         TB
	base       *url.URL
	httpClient *http.Client
	maxPages   int
	allowed    map[int]bool
}

// PageOption configures a PageChecker.
type PageOption func(*pageConfig)

type pageConfig struct {
	maxPages     int
	maxRedirects int
	allowed      map[int]bool
	timeout      time.Duration
}

func defaultPageConfig() pageConfig {
	return pageConfig{
		maxPages:     defaultMaxPages,
		maxRedirects: defaultMaxRedirects,
		allowed:      make(map[int]bool),
		timeout:      defaultPageTimeout,
	}
}

// WithMaxPages caps how many pages and resources a crawl fetches. A value
// below one keeps the default.
func WithMaxPages(limit int) PageOption {
	return func(config *pageConfig) {
		if limit > 0 {
			config.maxPages = limit
		}
	}
}

// WithPageRedirects caps how many redirects one request follows. A limit of
// zero stops at the first redirect; a negative value keeps the default.
func WithPageRedirects(limit int) PageOption {
	return func(config *pageConfig) {
		if limit >= 0 {
			config.maxRedirects = limit
		}
	}
}

// AllowStatus accepts status codes that would otherwise be reported, such as
// 401 or 403 on intentional protected pages. Statuses 500 and above are always
// reported.
func AllowStatus(codes ...int) PageOption {
	return func(config *pageConfig) {
		for _, code := range codes {
			if code >= 500 {
				continue
			}
			config.allowed[code] = true
		}
	}
}

// WithPageTimeout bounds one request, including its body read. A value below
// one nanosecond keeps the default.
func WithPageTimeout(timeout time.Duration) PageOption {
	return func(config *pageConfig) {
		if timeout > 0 {
			config.timeout = timeout
		}
	}
}

// NewPageChecker returns a checker that crawls the same test server as client.
//
// The checker shares the client's transport and cookie jar, but uses its own
// bounded redirect policy and timeout.
func NewPageChecker(tb TB, client *Client, opts ...PageOption) *PageChecker {
	tb.Helper()

	if client == nil {
		tb.Fatalf("stargotest: NewPageChecker requires a client")
		return nil
	}
	config := defaultPageConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}

	httpClient := *client.httpClient
	httpClient.Timeout = config.timeout
	httpClient.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= config.maxRedirects {
			return errPageRedirectLimit
		}
		if !sameOrigin(request.URL, client.base) {
			return http.ErrUseLastResponse
		}
		return nil
	}

	return &PageChecker{
		tb:         tb,
		base:       client.base,
		httpClient: &httpClient,
		maxPages:   config.maxPages,
		allowed:    config.allowed,
	}
}

// Check crawls from starts and fails tb with every problem found.
func (c *PageChecker) Check(starts ...string) *PageReport {
	c.tb.Helper()
	report := c.Collect(starts...)
	report.Assert(c.tb)
	return report
}

// Collect crawls from starts and returns the report without failing the test.
// An empty start list crawls nothing, and an invalid start or one outside the
// test server origin is skipped like an external link.
func (c *PageChecker) Collect(starts ...string) *PageReport {
	c.tb.Helper()

	report := &PageReport{}
	queue := make([]*url.URL, 0, len(starts))
	for _, start := range starts {
		if target, ok := c.resolveStart(start); ok {
			queue = append(queue, target)
		}
	}

	visited := make(map[string]bool)
	results := make(map[string]fetchResult)
	edges := make([]pageEdge, 0, len(starts)*4)
	limitReported := false

	for head := 0; head < len(queue); head++ {
		target := queue[head]
		key := canonicalURL(target)
		if visited[key] {
			continue
		}
		if len(report.Pages) >= c.maxPages {
			if !limitReported {
				report.Problems = append(report.Problems, PageProblem{
					Kind:   ProblemLimit,
					Page:   canonicalURL(target),
					Detail: fmt.Sprintf("stopped after %d pages", c.maxPages),
				})
				limitReported = true
			}
			break
		}
		visited[key] = true

		response, body, err := c.fetch(target)
		if err != nil {
			results[key] = fetchResult{err: err}
			if errors.Is(err, errPageRedirectLimit) {
				report.Problems = append(report.Problems, PageProblem{
					Kind:   ProblemRedirect,
					Page:   key,
					Detail: err.Error(),
				})
			} else {
				report.Problems = append(report.Problems, PageProblem{
					Kind:   ProblemFetch,
					Page:   key,
					Detail: err.Error(),
				})
			}
			continue
		}

		status := response.StatusCode
		report.Pages = append(report.Pages, PageResult{URL: key, Status: status})
		results[key] = fetchResult{status: status}
		if c.statusProblem(status) {
			report.Problems = append(report.Problems, PageProblem{
				Kind:   ProblemStatus,
				Page:   key,
				Status: status,
				Detail: http.StatusText(status),
			})
		}

		if !isHTMLResponse(response) {
			continue
		}

		pageURL := keyURL(target, response.Request)
		links, duplicates := extractPage(body, pageURL, c.base)
		for _, duplicate := range duplicates {
			report.Problems = append(report.Problems, PageProblem{
				Kind:    ProblemDuplicateID,
				Page:    key,
				Element: describeID(duplicate),
				Target:  duplicate,
			})
		}
		for _, link := range links {
			edges = append(edges, pageEdge{
				page:    key,
				element: link.element,
				target:  canonicalURL(link.target),
			})
			queue = append(queue, link.target)
		}
	}

	for _, edge := range edges {
		result, ok := results[edge.target]
		if !ok {
			continue
		}
		if result.err == nil && !c.statusProblem(result.status) {
			continue
		}
		detail := result.err
		report.Problems = append(report.Problems, PageProblem{
			Kind:    ProblemLink,
			Page:    edge.page,
			Element: edge.element,
			Target:  edge.target,
			Status:  result.status,
			Detail:  errorText(detail),
		})
	}

	return report
}

// CheckRoutes crawls every parameterless GET route in routes and fails tb with
// every problem found.
func (c *PageChecker) CheckRoutes(routes []stargo.RouteInfo) *PageReport {
	c.tb.Helper()
	return c.Check(parameterlessGETPaths(routes)...)
}

// CollectRoutes crawls every parameterless GET route in routes without failing
// the test.
func (c *PageChecker) CollectRoutes(routes []stargo.RouteInfo) *PageReport {
	c.tb.Helper()
	return c.Collect(parameterlessGETPaths(routes)...)
}

// CheckApp crawls every parameterless GET route registered on app and fails tb
// with every problem found.
func (c *PageChecker) CheckApp(app *stargo.App) *PageReport {
	c.tb.Helper()
	if app == nil {
		c.tb.Fatalf("stargotest: CheckApp requires an app")
		return nil
	}
	return c.CheckRoutes(app.Routes())
}

// CollectApp crawls every parameterless GET route registered on app without
// failing the test.
func (c *PageChecker) CollectApp(app *stargo.App) *PageReport {
	c.tb.Helper()
	if app == nil {
		c.tb.Fatalf("stargotest: CollectApp requires an app")
		return nil
	}
	return c.CollectRoutes(app.Routes())
}

type fetchResult struct {
	status int
	err    error
}

type pageEdge struct {
	page    string
	element string
	target  string
}

type extractedLink struct {
	element string
	target  *url.URL
}

func (c *PageChecker) fetch(target *url.URL) (*http.Response, []byte, error) {
	request, err := http.NewRequest(http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxPageBody+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read body: %w", err)
	}
	if len(body) > maxPageBody {
		return nil, nil, fmt.Errorf("body exceeds %d bytes", maxPageBody)
	}
	return response, body, nil
}

func (c *PageChecker) resolveStart(start string) (*url.URL, bool) {
	start = normalizeReference(start)
	if start == "" {
		start = "/"
	}
	reference, err := url.Parse(start)
	if err != nil {
		return nil, false
	}
	target := c.base.ResolveReference(reference)
	if !sameOrigin(target, c.base) {
		return nil, false
	}
	if target.Path == "" {
		target.Path = "/"
	}
	return target, true
}

func (c *PageChecker) statusProblem(status int) bool {
	if status >= http.StatusInternalServerError {
		return true
	}
	if status >= http.StatusOK && status < http.StatusBadRequest {
		return false
	}
	return !c.allowed[status]
}

func extractPage(body []byte, pageURL, origin *url.URL) ([]extractedLink, []string) {
	tokenizer := html.NewTokenizer(bytes.NewReader(body))
	links := make([]extractedLink, 0, 16)
	ids := make(map[string]bool)
	duplicates := make([]string, 0, 1)

	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := tokenizer.Token()
		tag := strings.ToLower(token.Data)

		var id string
		for _, attribute := range token.Attr {
			switch strings.ToLower(attribute.Key) {
			case "id":
				id = attribute.Val
			case "href", "src":
				if tag == "base" {
					continue
				}
				if target, ok := resolveLink(attribute.Val, pageURL, origin); ok {
					links = append(links, extractedLink{
						element: describeElement(tag, attribute.Key, attribute.Val),
						target:  target,
					})
				}
			}
		}
		if id == "" {
			continue
		}
		if ids[id] {
			if !containsString(duplicates, id) {
				duplicates = append(duplicates, id)
			}
			continue
		}
		ids[id] = true
	}
	return links, duplicates
}

func resolveLink(raw string, pageURL, origin *url.URL) (*url.URL, bool) {
	raw = normalizeReference(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return nil, false
	}
	reference, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	scheme := strings.ToLower(reference.Scheme)
	if scheme != "" && scheme != "http" && scheme != "https" {
		return nil, false
	}
	if scheme == "" && reference.Host == "" && reference.Path == "" && reference.RawQuery == "" {
		return nil, false
	}
	target := pageURL.ResolveReference(reference)
	if !sameOrigin(target, origin) {
		return nil, false
	}
	if target.Path == "" {
		target.Path = "/"
	}
	return target, true
}

// normalizeReference treats backslashes as path separators, the way browsers
// do. Without this, a link such as `\\external.example/path` looks like a local
// path to net/url while a browser would leave the test server.
func normalizeReference(raw string) string {
	return strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
}

func sameOrigin(target, origin *url.URL) bool {
	if target == nil || origin == nil {
		return false
	}
	return strings.EqualFold(target.Scheme, origin.Scheme) && strings.EqualFold(target.Host, origin.Host)
}

func canonicalURL(target *url.URL) string {
	if target == nil {
		return ""
	}
	canonical := *target
	canonical.Fragment = ""
	return canonical.String()
}

func keyURL(target *url.URL, request *http.Request) *url.URL {
	if request != nil && sameOrigin(request.URL, target) {
		return request.URL
	}
	return target
}

func isHTMLResponse(response *http.Response) bool {
	return strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "text/html")
}

func describeElement(tag, name, value string) string {
	element := "<" + strings.ToLower(tag) + " " + strings.ToLower(name) + `="` + value + `">`
	if len(element) > maxElementInProblem {
		return element[:maxElementInProblem] + "..."
	}
	return element
}

func describeID(id string) string {
	element := `id="` + id + `"`
	if len(element) > maxElementInProblem {
		return element[:maxElementInProblem] + "..."
	}
	return element
}

func containsString(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func parameterlessGETPaths(routes []stargo.RouteInfo) []string {
	seen := make(map[string]bool)
	paths := make([]string, 0, len(routes))
	for _, info := range routes {
		method := strings.ToUpper(strings.TrimSpace(info.Method))
		pattern := strings.TrimSpace(info.Pattern)
		if method == "" {
			fields := strings.Fields(pattern)
			if len(fields) > 1 && methodToken(fields[0]) {
				method = strings.ToUpper(fields[0])
				pattern = strings.TrimSpace(strings.Join(fields[1:], " "))
			}
		}
		if method != "" && method != http.MethodGet {
			continue
		}
		if info.Host != "" || strings.HasPrefix(pattern, "//") {
			continue
		}
		pattern, ok := concreteRoutePath(pattern)
		if !ok {
			continue
		}
		if seen[pattern] {
			continue
		}
		seen[pattern] = true
		paths = append(paths, pattern)
	}
	return paths
}

func methodToken(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// concreteRoutePath turns a method-free route pattern into a path the checker
// can request. Exact end-of-path patterns are concrete: `/{$}` is `/` and
// `/files/{$}` is `/files/`. Any other brace is a placeholder and has no
// value the checker may invent.
func concreteRoutePath(pattern string) (string, bool) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || !strings.HasPrefix(pattern, "/") {
		return "", false
	}
	if pattern == "/{$}" {
		return "/", true
	}
	if strings.HasSuffix(pattern, "/{$}") {
		return strings.TrimSuffix(pattern, "{$}"), true
	}
	if strings.ContainsAny(pattern, "{}?") {
		return "", false
	}
	return pattern, true
}
