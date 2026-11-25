// Package debug renders a development overlay with the route table, the current
// request, its trace identity, and live relay subjects.
//
// The inspector is disabled unless an application opts in, and it changes only
// complete HTML responses. Register its middleware before serving:
//
//	inspector := debug.New(
//		debug.WithRoutes(app.Routes),
//		debug.WithRelay(hub.Subjects),
//	)
//	app.Use(inspector.Middleware)
//
// Set STARGO_DEBUG=1 for a local run, or pass debug.Enabled(true) explicitly.
// Never enable the overlay in production: it exposes internals and buffers each
// HTML response so it can append the overlay.
package debug
