package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunSearchAgent_OfflineEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("format") != "json" {
			t.Errorf("unexpected request: %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"results": [
				{
					"title": "Go Context Package",
					"url": "https://pkg.go.dev/context",
					"content": "Package context defines the Context type, which carries deadlines and cancellation signals.",
					"engine": "google",
					"score": 1.0
				},
				{
					"title": "Go Concurrency Patterns: Context",
					"url": "https://go.dev/blog/context",
					"content": "In Go servers, each incoming request is handled in its own goroutine.",
					"engine": "duckduckgo",
					"score": 0.8
				}
			]
		}`))
	}))
	defer srv.Close()

	client := newScriptedSearchLLM("golang context cancel", 2)
	answer, events, err := runSearchAgent(context.Background(), client, srv.URL, nil, "golang context cancel")
	if err != nil {
		t.Fatalf("runSearchAgent: %v", err)
	}
	if !strings.Contains(answer, "https://pkg.go.dev/context") {
		t.Fatalf("expected answer to cite search result URL, got:\n%s", answer)
	}
	if len(events) < 2 {
		t.Fatalf("expected tool start and end events, got %v", events)
	}
}

func TestRunSearchAgent_LiveSearXNG(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("GOAGENT_SEARXNG_URL"))
	if baseURL == "" {
		t.Skip("set GOAGENT_SEARXNG_URL to run live SearXNG Agent end-to-end test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := newScriptedSearchLLM("golang context cancel", 3)
	answer, events, err := runSearchAgent(ctx, client, baseURL, []string{"stackoverflow", "wikipedia"}, "golang context cancel")
	if err != nil {
		t.Fatalf("runSearchAgent live: %v", err)
	}
	if !strings.Contains(answer, "http") {
		t.Fatalf("expected answer to contain live URLs, got:\n%s", answer)
	}
	t.Logf("events: %v\nanswer:\n%s", events, answer)
}
