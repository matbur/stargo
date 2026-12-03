// Package redirect validates and encodes redirect and navigation targets.
//
// A target is safe when it is an app-relative path, a network-path reference
// with a host, or an absolute http(s) URL. The same rules apply to Ctx.Redirect
// and sse.Stream.Navigate, so both reject the same input.
package redirect
