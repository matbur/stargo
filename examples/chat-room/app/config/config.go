// Package config reads the chat-room runtime configuration once at startup.
package config

import (
	"os"
	"strings"
)

// Config holds the runtime configuration for the example.
type Config struct {
	// DBPath is the SQLite database path. The default is in-memory.
	DBPath string
	// Addr is the listen address. The default is ":8080".
	Addr string
	// Hub reports whether this process mounts the relay hub endpoint.
	Hub bool
	// HubURL is the relay hub this process publishes through. Empty means the
	// relay stays process-local.
	HubURL string
	// RelayScope namespaces this process's durable relay history. Hub and node
	// processes sharing one database must use distinct scopes.
	RelayScope string
	// TraceSQL stores finished spans in the example's SQLite database.
	TraceSQL bool
}

// DefaultDBPath is used when CHAT_DB_PATH is unset or empty.
const DefaultDBPath = ":memory:"

// DefaultAddr is used when CHAT_ADDR is unset or empty.
const DefaultAddr = ":8080"

// FromEnv returns the configuration described by the environment.
//
// CHAT_HUB=1 mounts the relay hub at /relay/. CHAT_HUB_URL points a node at a
// hub, such as http://localhost:8080/relay. CHAT_TRACE_SQL=1 stores spans in
// the example's SQLite database. Setting both hub variables is rejected by main.
func FromEnv() Config {
	hubURL := strings.TrimSpace(os.Getenv("CHAT_HUB_URL"))
	hub := os.Getenv("CHAT_HUB") == "1"
	return Config{
		DBPath:     valueOrDefault("CHAT_DB_PATH", DefaultDBPath),
		Addr:       valueOrDefault("CHAT_ADDR", DefaultAddr),
		Hub:        hub,
		HubURL:     hubURL,
		RelayScope: valueOrDefault("CHAT_RELAY_SCOPE", defaultRelayScope(hub, hubURL)),
		TraceSQL:   os.Getenv("CHAT_TRACE_SQL") == "1",
	}
}

func defaultRelayScope(hub bool, hubURL string) string {
	switch {
	case hub:
		return "hub"
	case hubURL != "":
		return "node"
	default:
		return "local"
	}
}

func valueOrDefault(name, fallback string) string {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return value
}
