package stargo

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/matbur/stargo/internal/console"
	requestbody "github.com/matbur/stargo/internal/request"
	"github.com/matbur/stargo/route"
	"github.com/matbur/stargo/trace"
)

// Middleware wraps an http.Handler. Register middleware with Use or UseAt
// before the server starts.
type Middleware func(http.Handler) http.Handler

// MethodNotAllowedHandler answers a request whose path matches but whose method
// does not. The allowed methods come from the router's computed Allow header.
type MethodNotAllowedHandler func(*Ctx, []string) error

type middlewareScope struct {
	pattern    string
	middleware []Middleware
}

// hostRouteGroup holds the routes registered for one host template. Its own mux
// matches only the path part, so the standard library keeps path precedence,
// method handling, wildcards, redirects, and path values.
type hostRouteGroup struct {
	host       string
	matcher    route.Route
	mux        *http.ServeMux
	precedence int
	params     bool
}

// Option configures an App.
type Option func(*App)

// WithTracer sets the tracer. Passing nil disables tracing.
//
// Without this option an App uses the tracer described by the TRACE
// environment variables, which is nil when tracing is off.
func WithTracer(tracer *trace.Tracer) Option {
	return func(a *App) {
		a.tracer = tracer
		a.tracerSet = true
	}
}

// WithName sets the application name shown in console output. Without it the
// executable base name is used.
func WithName(name string) Option {
	return func(a *App) {
		a.name = strings.TrimSpace(name)
	}
}

// RouteInfo describes one registered route pattern.
type RouteInfo struct {
	// Method is the HTTP method, or empty when the route matches every method.
	Method string
	// Host is the host template, or empty for a hostless route.
	Host string
	// Pattern is the path pattern, without the method prefix.
	Pattern string
}

// App is an HTTP application: a mux, middleware, and a tracer.
type App struct {
	mux              *http.ServeMux
	notFound         *http.ServeMux
	methodNotAllowed *http.ServeMux
	middleware       []Middleware
	scopes           []middlewareScope
	hosts            map[string]*hostRouteGroup
	hostParams       []*hostRouteGroup
	tracer           *trace.Tracer
	tracerSet        bool
	name             string
	policy           RequestPolicy
	rootCtx          context.Context
	cancel           context.CancelFunc
	console          atomic.Pointer[console.Writer]
	inflight         atomic.Int64

	mu     sync.Mutex
	chain  http.Handler
	routes []RouteInfo
}

// New returns an application with tracing configured from the environment.
//
// Options are applied before the environment tracer is built, so WithName can
// supply the OpenTelemetry service name. WithTracer replaces the environment
// tracer entirely.
func New(opts ...Option) *App {
	rootCtx, cancel := context.WithCancel(context.Background())
	app := &App{
		mux:              http.NewServeMux(),
		notFound:         http.NewServeMux(),
		methodNotAllowed: http.NewServeMux(),
		hosts:            make(map[string]*hostRouteGroup),
		rootCtx:          rootCtx,
		cancel:           cancel,
		policy:           DefaultRequestPolicy(),
	}
	for _, opt := range opts {
		opt(app)
	}
	if !app.tracerSet {
		app.tracer = trace.FromEnv(trace.ServiceName(app.name))
	}
	return app
}

// Handle registers a handler for a route handle. The combined pattern is used
// both for dispatch and as the request span name. Middleware runs inside every
// matching scope and before the handler, in registration order.
func (a *App) Handle(routeHandle route.Route, handler Handler, middleware ...Middleware) {
	if routeHandle.Host() == "" {
		a.mux.Handle(routeHandle.Pattern(), a.routeHandler(routeHandle.Pattern(), handler, middleware))
	} else {
		a.handleHost(routeHandle, handler, middleware)
	}
	a.addRoute(routeHandle.Method(), routeHandle.Host(), routeHandle.Path())
}

// HandleFunc registers a handler for a raw net/http pattern. Use Handle with a
// route handle when the same path is also used to build links. Middleware runs
// inside every matching scope and before the handler, in registration order.
func (a *App) HandleFunc(pattern string, handler Handler, middleware ...Middleware) {
	a.mux.Handle(pattern, a.routeHandler(pattern, handler, middleware))
	a.addRoute("", "", pattern)
}

// HandleHTTP registers a standard http.Handler for a raw net/http pattern.
// The handler owns the response, while the framework records the request span,
// route attributes, and status and adopts incoming trace context. Middleware
// runs inside every matching scope and before the handler, in registration
// order.
func (a *App) HandleHTTP(pattern string, handler http.Handler, middleware ...Middleware) {
	if handler == nil {
		panic("stargo: handler is nil")
	}
	a.mux.Handle(pattern, a.routeHandlerHTTP(pattern, handler, middleware))
	a.addRoute("", "", pattern)
}

// Routes returns the registered route patterns in registration order.
func (a *App) Routes() []RouteInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.routes) == 0 {
		return []RouteInfo{}
	}
	routes := make([]RouteInfo, len(a.routes))
	copy(routes, a.routes)
	return routes
}

func (a *App) addRoute(method, host, pattern string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.routes = append(a.routes, RouteInfo{Method: method, Host: host, Pattern: pattern})
}

// handleHost registers one host-qualified route in the group for its canonical
// host template. Groups are tried by precedence at dispatch time.
func (a *App) handleHost(routeHandle route.Route, handler Handler, middleware []Middleware) {
	host := routeHandle.Host()

	a.mu.Lock()
	group := a.hosts[host]
	if group == nil {
		group = &hostRouteGroup{
			host:       host,
			matcher:    routeHandle,
			mux:        http.NewServeMux(),
			precedence: routeHandle.HostPrecedence(),
			params:     strings.Contains(host, "{"),
		}
		a.hosts[host] = group
		if group.params {
			a.hostParams = append(a.hostParams, group)
			sort.SliceStable(a.hostParams, func(i, j int) bool {
				return a.hostParams[i].precedence > a.hostParams[j].precedence
			})
		}
	}
	a.mu.Unlock()

	group.mux.Handle(hostMuxPattern(routeHandle), a.routeHandler(routeHandle.Pattern(), handler, middleware))
}

// hostMuxPattern is the path-only pattern registered in a host group's mux.
func hostMuxPattern(routeHandle route.Route) string {
	if method := routeHandle.Method(); method != "" {
		return method + " " + routeHandle.Path()
	}
	return routeHandle.Path()
}

// Use appends global middleware. The first registered middleware is the
// outermost. Register middleware before serving requests.
func (a *App) Use(middleware Middleware) {
	if middleware == nil {
		panic("stargo: middleware is nil")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.middleware = append(a.middleware, middleware)
	a.chain = nil
}

// UseAt appends middleware scoped to a path prefix. The middleware runs for the
// prefix path and its descendants, inside global middleware and outside route
// middleware. Matching scopes run from the shortest prefix to the longest; two
// scopes with the same prefix run in registration order. Register middleware
// before serving requests.
//
// A scope is a literal path prefix: "/api" matches "/api" and "/api/rooms" but
// not "/apix". A trailing slash is ignored, except for the root scope "/".
func (a *App) UseAt(pattern string, middleware ...Middleware) {
	pattern = normalizeScope(pattern)
	if len(middleware) == 0 {
		panic("stargo: UseAt requires at least one middleware")
	}
	for _, item := range middleware {
		if item == nil {
			panic("stargo: middleware is nil")
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.scopes = append(a.scopes, middlewareScope{
		pattern:    pattern,
		middleware: append([]Middleware(nil), middleware...),
	})
}

// NotFound registers a handler for paths that match no route. The handler runs
// with status 404 when it writes no response. Patterns use the standard mux path
// syntax, including placeholders, catch-alls, and subtree patterns; the most
// specific registered pattern wins. Without a matching handler the built-in
// net/http answer is sent.
func (a *App) NotFound(pattern string, handler Handler) {
	if handler == nil {
		panic("stargo: handler is nil")
	}
	validateErrorPattern(pattern)
	a.notFound.Handle(pattern, notFoundHandler{app: a, handler: handler})
}

// MethodNotAllowed registers a handler for paths that match a route without a
// matching method. The handler receives the allowed methods parsed from the
// router's Allow header; the header stays on the response unless the handler
// replaces it. The handler runs with status 405 when it writes no response.
// Patterns follow the same rules as NotFound.
func (a *App) MethodNotAllowed(pattern string, handler MethodNotAllowedHandler) {
	if handler == nil {
		panic("stargo: handler is nil")
	}
	validateErrorPattern(pattern)
	a.methodNotAllowed.Handle(pattern, methodNotAllowedHandler{app: a, handler: handler})
}

// Close cancels the application root context and drains the tracer.
func (a *App) Close() error {
	a.cancel()
	return a.tracer.Close()
}

// ServeHTTP implements http.Handler.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.inflight.Add(1)
	defer a.inflight.Add(-1)
	started := time.Now()

	a.mu.Lock()
	chain := a.chain
	if chain == nil {
		chain = a.buildChain()
		a.chain = chain
	}
	a.mu.Unlock()

	policy := a.policy
	r = r.WithContext(requestbody.WithMaxBody(r.Context(), policy.MaxBodyBytes))
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = requestbody.Limit(r.Body, policy.MaxBodyBytes, policy.BodyTimeout)
	}

	recorder := &statusRecorder{ResponseWriter: w}
	chain.ServeHTTP(recorder, r)

	if writer := a.console.Load(); writer != nil {
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		writer.Write(console.Block{
			Start:    started,
			Name:     r.Method + " " + r.URL.Path,
			Status:   status,
			Failed:   status >= 500,
			Duration: time.Since(started),
		})
	}
}

func (a *App) buildChain() http.Handler {
	return applyMiddleware(http.HandlerFunc(a.dispatch), a.middleware)
}

// dispatch sends a matched request through the mux so path values and
// Request.Pattern are populated, and answers an unmatched request itself.
func (a *App) dispatch(w http.ResponseWriter, r *http.Request) {
	if a.serveHostRoute(w, r) {
		return
	}
	if _, pattern := a.mux.Handler(r); pattern != "" {
		a.mux.ServeHTTP(w, r)
		return
	}
	a.serveUnmatched(w, r)
}

// serveHostRoute tries an exact host group first, then parameterized groups in
// precedence order. It reports whether a host-qualified route served the
// request; a miss falls through to the hostless mux.
func (a *App) serveHostRoute(w http.ResponseWriter, r *http.Request) bool {
	host := requestHost(r.Host)
	if host == "" {
		return false
	}

	a.mu.Lock()
	exact := a.hosts[host]
	params := append([]*hostRouteGroup(nil), a.hostParams...)
	a.mu.Unlock()

	if exact != nil && !exact.params {
		if _, pattern := exact.mux.Handler(r); pattern != "" {
			exact.mux.ServeHTTP(w, r)
			return true
		}
	}

	for _, group := range params {
		values, ok := group.matcher.HostMatches(host)
		if !ok {
			continue
		}
		if _, pattern := group.mux.Handler(r); pattern != "" {
			for name, value := range values {
				r.SetPathValue(name, value)
			}
			group.mux.ServeHTTP(w, r)
			return true
		}
	}
	return false
}

// requestHost returns the request host without its port, lowercased and without
// a trailing root dot.
func requestHost(hostport string) string {
	host := hostport
	if parsed, _, err := net.SplitHostPort(hostport); err == nil {
		host = parsed
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func (a *App) routeHandler(pattern string, handler Handler, middleware []Middleware) http.Handler {
	core := a.wrap(pattern, handler, middleware...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.withScopes(r.URL.Path, core).ServeHTTP(w, r)
	})
}

func (a *App) routeHandlerHTTP(pattern string, handler http.Handler, middleware []Middleware) http.Handler {
	core := a.wrapHTTP(pattern, handler, middleware...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.withScopes(r.URL.Path, core).ServeHTTP(w, r)
	})
}

func (a *App) wrap(pattern string, handler Handler, middleware ...Middleware) http.Handler {
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.serveCtx(w, r, pattern, 0, handler)
	})
	return applyMiddleware(core, middleware)
}

// serveCtx creates the request span and context, runs one handler, and turns its
// result into a response. defaultStatus is used when the handler writes
// nothing; zero keeps the normal 204 answer.
func (a *App) serveCtx(w http.ResponseWriter, r *http.Request, pattern string, defaultStatus int, handler Handler) {
	span := a.requestSpan(r, pattern)
	r = r.WithContext(trace.ContextWithSpan(r.Context(), span))
	injectResponseTrace(r.Context(), w.Header())
	c := &Ctx{
		W:             w,
		R:             r,
		Span:          span,
		app:           a,
		defaultStatus: defaultStatus,
	}
	c.Span.Attr("http.route", pattern)
	c.Span.Attr("http.method", r.Method)
	c.Span.Attr("http.path", r.URL.Path)
	defer c.Span.End()

	err, panicked := c.run(handler)
	if panicked != nil {
		c.handlePanic(panicked)
		return
	}
	if err != nil {
		c.handleError(err)
		return
	}
	c.finish()
}

// requestSpan continues an incoming W3C trace when the request carries one and
// otherwise starts a new trace.
func (a *App) requestSpan(r *http.Request, name string) *trace.Span {
	remote, ok := trace.ExtractContext(
		r.Header.Get("traceparent"),
		r.Header.Get("tracestate"),
	)
	if ok {
		return a.tracer.StartRemote(name, "request", remote)
	}
	return a.tracer.Start(name, "request")
}

func (a *App) wrapHTTP(pattern string, handler http.Handler, middleware ...Middleware) http.Handler {
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := a.requestSpan(r, pattern)
		r = r.WithContext(trace.ContextWithSpan(r.Context(), span))
		injectResponseTrace(r.Context(), w.Header())
		span.Attr("http.route", pattern)
		span.Attr("http.method", r.Method)
		span.Attr("http.path", r.URL.Path)
		defer span.End()

		recorder := &statusRecorder{ResponseWriter: w}
		handler.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		span.Attr("http.status", status)
	})
	return applyMiddleware(core, middleware)
}

func applyMiddleware(handler http.Handler, middleware []Middleware) http.Handler {
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	return handler
}

// withScopes wraps handler with every scope matching path. Short prefixes are
// outermost, so nested scopes run from the tree root down to the leaf.
func (a *App) withScopes(path string, handler http.Handler) http.Handler {
	a.mu.Lock()
	if len(a.scopes) == 0 {
		a.mu.Unlock()
		return handler
	}
	matched := make([]middlewareScope, 0, len(a.scopes))
	for _, scope := range a.scopes {
		if scopeMatches(scope.pattern, path) {
			matched = append(matched, scope)
		}
	}
	a.mu.Unlock()

	if len(matched) == 0 {
		return handler
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return len(matched[i].pattern) < len(matched[j].pattern)
	})
	for i := len(matched) - 1; i >= 0; i-- {
		handler = applyMiddleware(handler, matched[i].middleware)
	}
	return handler
}

func scopeMatches(pattern, path string) bool {
	if pattern == "/" {
		return true
	}
	if !strings.HasPrefix(path, pattern) {
		return false
	}
	return len(path) == len(pattern) || path[len(pattern)] == '/'
}

func normalizeScope(pattern string) string {
	if pattern == "" {
		panic("stargo: scope pattern is required")
	}
	if !strings.HasPrefix(pattern, "/") {
		panic("stargo: scope pattern must start with '/'")
	}
	if strings.ContainsAny(pattern, " \t\r\n?#") {
		panic("stargo: scope pattern must be a path prefix")
	}
	if pattern != "/" {
		pattern = strings.TrimRight(pattern, "/")
		if pattern == "" {
			pattern = "/"
		}
	}
	return pattern
}

func validateErrorPattern(pattern string) {
	if pattern == "" {
		panic("stargo: error pattern is required")
	}
	if !strings.HasPrefix(pattern, "/") {
		panic("stargo: error pattern must start with '/'")
	}
	if strings.ContainsAny(pattern, " \t\r\n?#") {
		panic("stargo: error pattern must be a path pattern")
	}
}

type allowedMethodsKey struct{}

type notFoundHandler struct {
	app     *App
	handler Handler
}

func (h notFoundHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.app.serveError(w, r, http.StatusNotFound, h.handler)
}

type methodNotAllowedHandler struct {
	app     *App
	handler MethodNotAllowedHandler
}

func (h methodNotAllowedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	allowed, _ := r.Context().Value(allowedMethodsKey{}).([]string)
	handler := func(c *Ctx) error { return h.handler(c, allowed) }
	h.app.serveError(w, r, http.StatusMethodNotAllowed, handler)
}

// serveUnmatched captures the built-in answer for an unmatched request and
// replaces it with a custom handler when one matches. A replay preserves the
// built-in status, headers, and body exactly.
func (a *App) serveUnmatched(w http.ResponseWriter, r *http.Request) {
	captured := &capturedResponse{header: make(http.Header)}
	a.mux.ServeHTTP(captured, r)
	status := captured.status
	if status == 0 {
		status = http.StatusNotFound
	}

	if status == http.StatusNotFound {
		if handler, pattern := a.notFound.Handler(r); pattern != "" {
			if _, ok := handler.(notFoundHandler); ok {
				a.notFound.ServeHTTP(w, r)
				return
			}
		}
	}

	if status == http.StatusMethodNotAllowed {
		allowedHeader := captured.header.Values("Allow")
		if handler, pattern := a.methodNotAllowed.Handler(r); pattern != "" {
			if _, ok := handler.(methodNotAllowedHandler); ok {
				for _, value := range allowedHeader {
					w.Header().Add("Allow", value)
				}
				r = r.WithContext(context.WithValue(r.Context(), allowedMethodsKey{}, parseAllowed(allowedHeader)))
				a.methodNotAllowed.ServeHTTP(w, r)
				return
			}
		}
	}

	span := a.requestSpan(r, "unmatched")
	span.Attr("http.method", r.Method)
	span.Attr("http.path", r.URL.Path)
	span.Attr("http.status", status)
	injectResponseTrace(trace.ContextWithSpan(r.Context(), span), w.Header())
	defer span.End()
	captured.replay(w)
}

// injectResponseTrace writes the response trace context unless an outer layer
// already set one. Injecting before the handler runs keeps a handler's own
// traceparent, and this guard keeps a middleware's value as well.
func injectResponseTrace(ctx context.Context, header http.Header) {
	if header == nil || header.Get("traceparent") != "" {
		return
	}
	trace.Inject(ctx, header)
}

// serveError runs a custom error handler with the status it defaults to when it
// writes no response, inside the scopes matching the request path.
func (a *App) serveError(w http.ResponseWriter, r *http.Request, status int, handler Handler) {
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.serveCtx(w, r, "unmatched", status, handler)
	})
	a.withScopes(r.URL.Path, core).ServeHTTP(w, r)
}

func parseAllowed(values []string) []string {
	var allowed []string
	for _, value := range values {
		for _, method := range strings.Split(value, ",") {
			method = strings.TrimSpace(method)
			if method != "" {
				allowed = append(allowed, method)
			}
		}
	}
	return allowed
}

// capturedResponse buffers the built-in answer for an unmatched request.
type capturedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *capturedResponse) Header() http.Header { return c.header }

func (c *capturedResponse) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *capturedResponse) Write(body []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(body)
}

func (c *capturedResponse) Flush() {}

func (c *capturedResponse) replay(w http.ResponseWriter) {
	for key, values := range c.header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if c.body.Len() > 0 {
		_, _ = w.Write(c.body.Bytes())
	}
}

// statusRecorder observes the status written by the mux for unmatched
// requests and exposes the underlying writer to http.ResponseController.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
