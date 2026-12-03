package config_test

import (
	"testing"

	"github.com/matbur/stargo/examples/chat-room/app/config"
)

func TestDefaults(t *testing.T) {
	t.Setenv("CHAT_DB_PATH", "")
	t.Setenv("CHAT_ADDR", "")
	t.Setenv("CHAT_HUB", "")
	t.Setenv("CHAT_HUB_URL", "")
	t.Setenv("CHAT_RELAY_SCOPE", "")
	t.Setenv("CHAT_TRACE_SQL", "")

	got := config.FromEnv()
	if got.DBPath != config.DefaultDBPath {
		t.Fatalf("DBPath = %q, want %q", got.DBPath, config.DefaultDBPath)
	}
	if got.Addr != config.DefaultAddr {
		t.Fatalf("Addr = %q, want %q", got.Addr, config.DefaultAddr)
	}
	if got.Hub || got.HubURL != "" {
		t.Fatalf("cluster config = %+v, want disabled", got)
	}
	if got.RelayScope != "local" {
		t.Fatalf("RelayScope = %q, want local", got.RelayScope)
	}
	if got.TraceSQL {
		t.Fatal("TraceSQL = true, want false")
	}
}

func TestRelayScopeDefaults(t *testing.T) {
	t.Setenv("CHAT_RELAY_SCOPE", "")
	t.Setenv("CHAT_HUB", "1")
	if got := config.FromEnv().RelayScope; got != "hub" {
		t.Fatalf("hub RelayScope = %q, want hub", got)
	}

	t.Setenv("CHAT_HUB", "")
	t.Setenv("CHAT_HUB_URL", "http://localhost:8080/relay")
	if got := config.FromEnv().RelayScope; got != "node" {
		t.Fatalf("node RelayScope = %q, want node", got)
	}
}

func TestOverrides(t *testing.T) {
	t.Setenv("CHAT_DB_PATH", "/tmp/chat.db")
	t.Setenv("CHAT_ADDR", ":9090")
	t.Setenv("CHAT_HUB", "1")
	t.Setenv("CHAT_HUB_URL", " http://localhost:8080/relay ")
	t.Setenv("CHAT_RELAY_SCOPE", "custom")
	t.Setenv("CHAT_TRACE_SQL", "1")

	got := config.FromEnv()
	if got.DBPath != "/tmp/chat.db" {
		t.Fatalf("DBPath = %q, want /tmp/chat.db", got.DBPath)
	}
	if got.Addr != ":9090" {
		t.Fatalf("Addr = %q, want :9090", got.Addr)
	}
	if !got.Hub {
		t.Fatal("Hub = false, want true")
	}
	if got.HubURL != "http://localhost:8080/relay" {
		t.Fatalf("HubURL = %q", got.HubURL)
	}
	if got.RelayScope != "custom" {
		t.Fatalf("RelayScope = %q, want custom", got.RelayScope)
	}
	if !got.TraceSQL {
		t.Fatal("TraceSQL = false, want true")
	}
}
