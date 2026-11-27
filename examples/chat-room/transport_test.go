package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matbur/stargo"
	chatdb "github.com/matbur/stargo/examples/chat-room/app/db"
	"github.com/matbur/stargo/examples/chat-room/app/features/room"
	"github.com/matbur/stargo/relay"
	"github.com/matbur/stargo/relay/httptransport"
	stargotest "github.com/matbur/stargo/testing"
)

const clusterIdentity = `{"user_id":"u1","username":"HappyFox","color":"#000"}`

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func nextPatchContaining(t *testing.T, stream *stargotest.Stream, needle string) stargotest.Patch {
	t.Helper()

	for range 20 {
		patch, ok := stream.NextPatch()
		if !ok {
			t.Fatalf("stream ended before a patch contained %q", needle)
		}
		if strings.Contains(patch.Elements, needle) {
			return patch
		}
	}
	t.Fatalf("no patch contained %q", needle)
	return stargotest.Patch{}
}

// TestClusterTransportDeliversMessage runs a hub process and a node process
// against one SQLite file, then proves that a message stored through the hub
// reaches a live stream opened on the node.
func TestClusterTransportDeliversMessage(t *testing.T) {
	t.Parallel()

	dsn := filepath.Join(t.TempDir(), "chat.db") + "?_pragma=busy_timeout(5000)"

	hubDatabase, err := chatdb.Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = hubDatabase.Close() })
	if err := hubDatabase.ApplySchema(room.Schema); err != nil {
		t.Fatalf("ApplySchema() error = %v", err)
	}

	nodeDatabase, err := chatdb.Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = nodeDatabase.Close() })

	hubRelay := relay.New[struct{}](relay.WithHistory(256))
	hubApp := newApp(hubDatabase, hubRelay, stargo.WithTracer(nil))
	hubApp.HandleHTTP("POST /relay/publish", httptransport.PublishHandler(hubRelay))
	hubApp.HandleHTTP("GET /relay/events", httptransport.EventsHandler(hubRelay))
	t.Cleanup(func() {
		_ = hubApp.Close()
		_ = hubRelay.Close()
	})
	hubServer := httptest.NewServer(hubApp)
	t.Cleanup(hubServer.Close)

	nodeRelay := relay.NewWithTransport[struct{}](
		httptransport.NewClient[struct{}](hubServer.URL+"/relay"),
		relay.WithHistory(256),
	)
	nodeApp := newApp(nodeDatabase, nodeRelay, stargo.WithTracer(nil))
	t.Cleanup(func() {
		_ = nodeApp.Close()
		_ = nodeRelay.Close()
	})
	waitFor(t, "node subscription at the hub", func() bool { return hubRelay.Subscriptions() > 0 })

	added, err := room.AddRoom(hubDatabase, "Design Chat", "UI talk")
	if err != nil {
		t.Fatalf("AddRoom() error = %v", err)
	}
	if err := room.AddUser(hubDatabase, room.User{
		ID: "u1", RoomID: added.ID, Username: "HappyFox", Color: "#000",
	}); err != nil {
		t.Fatalf("AddUser() error = %v", err)
	}

	nodeClient := stargotest.NewClient(t, nodeApp)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	target := "/rooms/" + added.ID + "/live?datastar=" + url.QueryEscape(clusterIdentity)
	stream := nodeClient.Open(nodeClient.Request(http.MethodGet, target).WithContext(ctx))
	t.Cleanup(func() { _ = stream.Close() })
	if _, ok := stream.NextPatch(); !ok {
		t.Fatal("NextPatch() returned no initial patch")
	}

	hubClient := stargotest.NewClient(t, hubApp)
	hubClient.Do(hubClient.Request(
		http.MethodPost,
		"/rooms/"+added.ID+"/send",
		stargotest.WithBody("application/json", []byte(
			`{"user_id":"u1","username":"HappyFox","color":"#000","message":"hello across nodes"}`,
		)),
	)).AssertStatus(http.StatusNoContent)

	patch := nextPatchContaining(t, stream, "hello across nodes")
	if patch.Selector != "#room-live" {
		t.Fatalf("patch selector = %q, want #room-live", patch.Selector)
	}
}
