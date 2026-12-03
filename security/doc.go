// Package security provides baseline response headers and a same-origin gate
// for unsafe requests.
//
// Register both next to token CSRF protection:
//
//	app.Use(security.Headers())
//	app.Use(manager.Middleware())
//	app.Use(security.SameOrigin())
//	app.Use(csrf.Middleware())
//
// Headers adds nosniff, a frame policy, and a referrer policy, with opt-in
// HSTS. SameOrigin rejects a state-changing request that browser headers show
// came from another origin. It complements token CSRF; it does not replace the
// token for browsers that send neither Sec-Fetch-Site nor Origin.
package security
