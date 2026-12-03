// Package datastar builds Datastar attributes and action expressions from
// typed inputs instead of raw attribute strings.
//
// Import it as ds:
//
//	import ds "github.com/matbur/stargo/datastar"
//
//	ds.On("click", ds.Post("/cart"))
//	ds.On("submit", submit, ds.WithPrevent())
//	ds.On("input", typing, ds.WithDebounce(500*time.Millisecond))
//
// Actions accept the same options as Datastar's fetch actions:
//
//	ds.Post("/rooms", ds.WithForm(), ds.WithSelector("#create-room"))
//
// State and binding attributes cover the rest of the Datastar surface:
//
//	ds.Init(ds.Get("/live"))
//	ds.Signals(map[string]any{"count": 0}, ds.WithIfMissing())
//	ds.Bind("message")
//	ds.Attr("disabled", "!$message")
//
// Map forms render several reactive values in one object, and the event
// variants cover viewport, interval, and signal patch listeners:
//
//	ds.Attrs(map[string]string{"open": "sidebarOpen"})
//	ds.Classes(map[string]string{"hidden": "!$open"})
//	ds.Styles(map[string]string{"width": "$pct + '%'"})
//	ds.Computeds(map[string]string{"total": "$a + $b"})
//	ds.OnIntersect("load()", ds.WithIntersectOnce())
//	ds.OnInterval("tick()", ds.WithIntervalDuration(2*time.Second))
//	ds.OnSignalPatch("save()", ds.WithSignalPatchInclude("draft"))
//
// The remaining helpers cover processing and storage controls:
//
//	ds.Ignore()
//	ds.IgnoreMorph()
//	ds.Indicator("saving")
//	ds.Ref("searchInput")
//	ds.Persist(ds.WithPersistKey("prefs"))
//	ds.PreserveAttr("data-testid", "id")
//	ds.JSONSignals(ds.WithJSONSignalsTerse())
//
// The parity helpers add URL synchronization, animation and resize listeners,
// single signal patches, and more actions:
//
//	ds.Query("/search", ds.WithQueries(map[string]string{"page": "2"}))
//	ds.Clipboard("copied")
//	ds.Intl(ds.IntlDateTime, "$date", ds.WithIntlLocale("en"))
//	ds.Fit("$value", 0, 100, 0, 1, ds.WithFitRound())
//	ds.SetAll("false", ds.WithFilterInclude("draft"))
//	ds.ToggleAll(ds.WithFilterExclude("secret"))
//	ds.OnRaf("draw()", ds.WithRafThrottle(100*time.Millisecond))
//	ds.OnResize("layout()", ds.WithResizeDebounce(50*time.Millisecond))
//	ds.QueryString(ds.WithQueryStringHistory())
//	ds.ReplaceURL("`/page/${$page}`")
//	ds.ScrollIntoView(ds.WithScrollBehavior(ds.ScrollSmooth))
//	ds.ViewTransition("$id")
//	ds.Signal("ui.open", "$open")
//
// Clipboard, Intl, Fit, and the URL, scroll, resize, animation, and
// view-transition attributes are Pro in upstream Datastar; the free bundle
// ignores them, so load the Pro bundle to use them.
//
// Effect takes several expressions, and On and Init append statements through
// options. Debounce and Throttle are typed timings with edge control:
//
//	ds.Effect("el.focus()", "save()")
//	ds.On("submit", "save()", ds.WithOnStatements("$open = false"), ds.WithPrevent())
//	ds.Init("setup()", ds.WithInitStatements("$ready = true"))
//	ds.WithDebounce(300*time.Millisecond, ds.WithLeading())
//
// IsDatastar detects a Datastar request, ModuleScript loads the pinned browser
// module, and Literal turns data into a JavaScript literal:
//
//	ds.IsDatastar(c.R)
//	ds.ModuleScript()
//	ds.Literal("O'Brien")
//
// New returns an instance for a Datastar bundle built with a custom attribute
// prefix:
//
//	star := ds.New("data-star-")
//	star.On("click", expr)
//
// The prefix must match the bundle loaded by the page, and the same prefix
// must be used for pages, SSE patches, and raw HTML.
//
// Signal payloads are JSON data. Expressions, map values, action payload
// values, and signal filter patterns are trusted JavaScript; never pass
// user-controlled text as an expression or payload value.
package datastar
