package datastar_test

import (
	"strings"
	"testing"
	"time"

	ds "github.com/matbur/stargo/datastar"
)

func TestFreeAttributes(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{
			"raf",
			renderNode(t, ds.OnRaf("draw()")),
			` data-on-raf="draw()"`,
		},
		{
			"throttled raf",
			renderNode(t, ds.OnRaf("draw()", ds.WithRafThrottle(100*time.Millisecond))),
			` data-on-raf__throttle.100ms="draw()"`,
		},
		{
			"resize",
			renderNode(t, ds.OnResize("layout()", ds.WithResizeDebounce(50*time.Millisecond))),
			` data-on-resize__debounce.50ms="layout()"`,
		},
		{
			"resize order",
			renderNode(t, ds.OnResize("layout()", ds.WithResizeThrottle(100*time.Millisecond), ds.WithResizeDebounce(50*time.Millisecond))),
			` data-on-resize__debounce.50ms__throttle.100ms="layout()"`,
		},
		{
			"query string",
			renderNode(t, ds.QueryString()),
			` data-query-string`,
		},
		{
			"query string history",
			renderNode(t, ds.QueryString(ds.WithQueryStringHistory())),
			` data-query-string__history`,
		},
		{
			"query string filtered",
			renderNode(t, ds.QueryString(ds.WithQueryStringFilterEmpty(), ds.WithQueryStringInclude("page"))),
			` data-query-string__filter="{&#39;include&#39;:&#39;page&#39;}"`,
		},
		{
			"replace url",
			renderNode(t, ds.ReplaceURL("`/page/${$page}`")),
			` data-replace-url="` + "`/page/${$page}`" + `"`,
		},
		{
			"view transition",
			renderNode(t, ds.ViewTransition("$id")),
			` data-view-transition="$id"`,
		},
		{
			"scroll",
			renderNode(t, ds.ScrollIntoView(ds.WithScrollBehavior(ds.ScrollSmooth), ds.WithScrollVertical(ds.ScrollCenter))),
			` data-scroll-into-view__smooth__vcenter`,
		},
		{
			"scroll focus",
			renderNode(t, ds.ScrollIntoView(ds.WithScrollFocus())),
			` data-scroll-into-view__focus`,
		},
		{
			"scroll default",
			renderNode(t, ds.ScrollIntoView()),
			` data-scroll-into-view`,
		},
		{
			"signal",
			renderNode(t, ds.Signal("name", "$input")),
			` data-signals="{&#39;name&#39;:($input)}"`,
		},
		{
			"nested signal",
			renderNode(t, ds.Signal("ui.open", "$open")),
			` data-signals="{&#39;ui&#39;:{&#39;open&#39;:($open)}}"`,
		},
		{
			"if missing signal",
			renderNode(t, ds.Signal("count", "0", ds.WithSignalIfMissing())),
			` data-signals__ifmissing="{&#39;count&#39;:(0)}"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestFreeAttributePrefix(t *testing.T) {
	star := ds.New("data-star-")
	got := renderNode(t, star.OnRaf("draw()"))
	if got != ` data-star-on-raf="draw()"` {
		t.Fatalf("aliased attribute = %q", got)
	}
	if !strings.HasPrefix(got, " data-star-") {
		t.Fatalf("aliased attribute lost its prefix: %q", got)
	}
}

func TestFreeAttributePanics(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{"bad raf timing", func() { ds.OnRaf("draw()", ds.WithRafThrottleTiming(ds.Debounce(time.Second))) }},
		{"bad resize timing", func() { ds.OnResize("layout()", ds.WithResizeDebounceTiming(ds.Throttle(time.Second))) }},
		{"invalid query pattern", func() { ds.QueryString(ds.WithQueryStringInclude("a/b")) }},
		{"invalid behavior", func() { ds.ScrollIntoView(ds.WithScrollBehavior(ds.ScrollBehavior("bounce"))) }},
		{"invalid horizontal", func() { ds.ScrollIntoView(ds.WithScrollHorizontal(ds.ScrollAlign("middle"))) }},
		{"invalid vertical", func() { ds.ScrollIntoView(ds.WithScrollVertical(ds.ScrollAlign("middle"))) }},
		{"empty signal expression", func() { ds.Signal("name", "") }},
		{"invalid signal name", func() { ds.Signal("ui..open", "$open") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanic(t, "datastar:", tt.fn)
		})
	}
}
