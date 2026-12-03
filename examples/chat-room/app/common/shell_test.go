package common_test

import (
	"strings"
	"testing"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	ds "github.com/matbur/stargo/datastar"
	"github.com/matbur/stargo/examples/chat-room/app/common"
	stargotest "github.com/matbur/stargo/testing"
)

func TestPageShell(t *testing.T) {
	t.Parallel()

	html := stargotest.Render(t, common.Page(h.Main(g.Text("feature body"))))

	checks := []string{
		"<!doctype html>",
		`<html lang="en">`,
		`<title>Stario Chat</title>`,
		"<style>",
		".lobby-container",
		"<main>feature body</main>",
		ds.CDNURL,
		`type="module"`,
	}
	for _, want := range checks {
		if !strings.Contains(html, want) {
			t.Fatalf("shell missing %q", want)
		}
	}

	if strings.Contains(html, "<link") {
		t.Fatal("shell loads an external stylesheet")
	}
}
