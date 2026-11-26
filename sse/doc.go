// Package sse writes Datastar Server-Sent Events to one HTTP response.
//
// A Stream is created per response and owns every write to it. Each event is
// encoded into one buffer, written once, and flushed, so the client receives
// complete events as soon as they are produced.
//
// A stream created with WithRequest compresses events with brotli, zstd, or
// gzip when the request accepts one. Ctx.Stream passes the request
// automatically.
//
// Event ids can carry relay cursors: pass sse.WithEventID(event.ID()) for a
// relay event, then read the browser's cursor on reconnect with LastEventID and
// resume through relay.SubscribeFrom. The stream itself keeps no history.
package sse
