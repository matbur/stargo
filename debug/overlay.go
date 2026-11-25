package debug

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/matbur/stargo"
)

type overlayInfo struct {
	Method   string
	Path     string
	Route    string
	Status   int
	Duration time.Duration
	TraceID  string
	SpanID   string
	Routes   []stargo.RouteInfo
	Subjects []string
}

func renderOverlay(info overlayInfo) []byte {
	var b strings.Builder
	b.WriteString(`<div id="stargo-debug" data-ignore-morph style="position:fixed;right:12px;bottom:12px;z-index:2147483647;width:min(420px,calc(100vw - 24px));max-height:60vh;display:flex;flex-direction:column;background:#111;color:#eee;border:1px solid #444;border-radius:6px;font:12px/1.45 ui-monospace,SFMono-Regular,Menlo,monospace;box-shadow:0 6px 24px rgba(0,0,0,.45);overflow:hidden">`)
	b.WriteString(`<div data-stargo-drag style="display:flex;justify-content:space-between;align-items:center;gap:8px;padding:6px 8px;background:#1c1c1c;border-bottom:1px solid #444;cursor:grab;touch-action:none;user-select:none"><strong>Stargo debug</strong><span style="color:#888">STARGO_DEBUG</span></div>`)
	b.WriteString(`<div style="overflow:auto;padding:8px">`)

	b.WriteString(`<dl style="display:grid;grid-template-columns:auto 1fr;gap:2px 10px;margin:0 0 8px">`)
	definition(&b, "method", escaped(info.Method))
	definition(&b, "path", escaped(info.Path))
	definition(&b, "route", placeholder(info.Route, "unmatched"))
	definition(&b, "status", fmt.Sprint(info.Status))
	definition(&b, "duration", escaped(info.Duration.Round(time.Microsecond).String()))
	definition(&b, "trace", placeholder(info.TraceID, "tracing off"))
	definition(&b, "span", placeholder(info.SpanID, "tracing off"))
	b.WriteString(`</dl>`)

	b.WriteString(`<h4 style="margin:10px 0 4px;font-size:12px;color:#9cdcfe">Routes</h4>`)
	if len(info.Routes) == 0 {
		b.WriteString(`<p style="margin:0;color:#888">no registered routes</p>`)
	} else {
		b.WriteString(`<ul style="margin:0;padding-left:16px">`)
		for _, route := range info.Routes {
			method := route.Method
			if method == "" {
				method = "*"
			}
			b.WriteString(`<li><span style="color:#c586c0">`)
			b.WriteString(html.EscapeString(method))
			b.WriteString(`</span> `)
			b.WriteString(html.EscapeString(route.Pattern))
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul>`)
	}

	b.WriteString(`<h4 style="margin:10px 0 4px;font-size:12px;color:#9cdcfe">Relay</h4>`)
	if len(info.Subjects) == 0 {
		b.WriteString(`<p style="margin:0;color:#888">no active subscriptions</p>`)
	} else {
		b.WriteString(`<ul style="margin:0;padding-left:16px">`)
		for _, subject := range info.Subjects {
			b.WriteString(`<li>`)
			b.WriteString(html.EscapeString(subject))
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul>`)
	}

	b.WriteString(`</div></div>`)
	b.WriteString(overlayScript)
	return []byte(b.String())
}

func definition(b *strings.Builder, name, value string) {
	b.WriteString(`<dt style="color:#888">`)
	b.WriteString(html.EscapeString(name))
	b.WriteString(`</dt><dd style="margin:0;overflow-wrap:anywhere">`)
	b.WriteString(value)
	b.WriteString(`</dd>`)
}

func escaped(value string) string {
	if value == "" {
		return `<span style="color:#888">-</span>`
	}
	return html.EscapeString(value)
}

func placeholder(value, fallback string) string {
	if value == "" {
		return `<span style="color:#888">` + html.EscapeString(fallback) + `</span>`
	}
	return html.EscapeString(value)
}

const overlayScript = `<script>
(function () {
	var box = document.getElementById('stargo-debug');
	if (!box) return;
	var bar = box.querySelector('[data-stargo-drag]');
	if (!bar) return;
	var dragging = false, startX = 0, startY = 0, originX = 0, originY = 0;
	bar.addEventListener('pointerdown', function (event) {
		if (event.target.closest('button')) return;
		var rect = box.getBoundingClientRect();
		box.style.left = rect.left + 'px';
		box.style.top = rect.top + 'px';
		box.style.right = 'auto';
		box.style.bottom = 'auto';
		dragging = true;
		startX = event.clientX;
		startY = event.clientY;
		originX = rect.left;
		originY = rect.top;
		bar.setPointerCapture(event.pointerId);
	});
	bar.addEventListener('pointermove', function (event) {
		if (!dragging) return;
		var left = Math.max(0, Math.min(window.innerWidth - 60, originX + event.clientX - startX));
		var top = Math.max(0, Math.min(window.innerHeight - 30, originY + event.clientY - startY));
		box.style.left = left + 'px';
		box.style.top = top + 'px';
	});
	bar.addEventListener('pointerup', function () { dragging = false; });
	bar.addEventListener('pointercancel', function () { dragging = false; });
	window.stargoDebug = box;
})();
</script>`
