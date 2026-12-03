// Package route declares HTTP routes as immutable values.
//
// A route handle carries a method, a host template, a path template, and the
// combined pattern used for registration and span names. The same handle builds
// URLs, so a target is written once:
//
//	var ROOM   = route.Get("/rooms/{id}")
//	var TENANT = route.Get("//{tenant}.example.com/rooms/{id}")
//
//	app.Handle(ROOM, room)
//	link := ROOM.Href("42")                          // /rooms/42
//	link = TENANT.HrefNamed("tenant", "acme", "id", "42") // //acme.example.com/rooms/42
package route
