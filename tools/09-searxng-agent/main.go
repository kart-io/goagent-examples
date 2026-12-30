// Package main demonstrates an end-to-end GoAgent workflow using a self-hosted
// SearXNG backend via github.com/kart-io/goagent-contrib/tools/search.
//
// Two LLM modes are supported:
//   - Live OpenAI mode: when OPENAI_API_KEY is set (optional OPENAI_BASE_URL, OPENAI_MODEL).
//   - Deterministic scripted mode (default): uses testing/mocks.ScriptedClient to
//     drive a real tool-calling loop against the live SearXNG instance without
//     requiring any paid LLM API key.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	contribsearch "github.com/kart-io/goagent-contrib/tools/search"
	"github.com/kart-io/goagent/builder"
	"github.com/kart-io/goagent/codec/json"
	"github.com/kart-io/goagent/core/observe"
	"github.com/kart-io/goagent/execution"
	"github.com/kart-io/goagent/interfaces"
	"github.com/kart-io/goagent/llm"
	"github.com/kart-io/goagent/llm/providers"
	"github.com/kart-io/goagent/testing/mocks"
	"github.com/kart-io/goagent/tools"
	coresearch "github.com/kart-io/goagent/tools/search"
)

func main() {
	defaultURL := os.Getenv("GOAGENT_SEARXNG_URL")
	if defaultURL == "" {
		defaultURL = "http://127.0.0.1:18080"
	}

	searxURL := flag.String("url", defaultURL, "SearXNG instance base URL")
	query := flag.String("q", "golang context cancel best practices", "User question for the Agent")
	enginesRaw := flag.String("engines", "stackoverflow,wikipedia", "Comma-separated SearXNG engines (empty for instance default)")
	maxResults := flag.Int("n", 3, "Maximum number of search results requested by the Agent")
	timeout := flag.Duration("timeout", 45*time.Second, "End-to-end execution timeout")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	var engines []string
	if strings.TrimSpace(*enginesRaw) != "" {
		engines = strings.Split(*enginesRaw, ",")
	}

	client, mode, err := resolveLLMClient(*query, *maxResults)
	if err != nil {
		log.Fatalf("create LLM client: %v", err)
	}

	fmt.Printf("Mode:    %s\n", mode)
	fmt.Printf("SearXNG: %s (engines=%q)\n", *searxURL, *enginesRaw)
	fmt.Printf("Query:   %s\n\n", *query)

	answer, events, err := runSearchAgent(ctx, client, *searxURL, engines, *query)
	if err != nil {
		log.Fatalf("agent execution failed: %v", err)
	}

	fmt.Println("=== Observed Execution Events ===")
	for _, ev := range events {
		fmt.Printf("  - %s\n", ev)
	}
	fmt.Println("\n=== Agent Answer ===")
	fmt.Println(answer)
}

func resolveLLMClient(query string, maxResults int) (llm.Client, string, error) {
	if apiKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); apiKey != "" {
		model := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
		if model == "" {
			model = "gpt-4o-mini"
		}
		opts := []llm.ClientOption{
			llm.WithAPIKey(apiKey),
			llm.WithModel(model),
			llm.WithTimeout(30 * time.Second),
		}
		if baseURL := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL")); baseURL != "" {
			opts = append(opts, llm.WithBaseURL(baseURL))
		}
		client, err := providers.NewOpenAIWithOptions(opts...)
		if err != nil {
			return nil, "", err
		}
		return client, fmt.Sprintf("OpenAI (%s)", model), nil
	}
	return newScriptedSearchLLM(query, maxResults), "Scripted LLM (set OPENAI_API_KEY for live LLM)", nil
}

// newScriptedSearchLLM simulates a 2-turn tool-calling LLM:
//  1. Emits a structured tool call to "search" with the user's query.
//  2. Reads the real SearXNG tool output from the conversation messages and
//     synthesizes a final response citing the retrieved URLs.
func newScriptedSearchLLM(query string, maxResults int) *mocks.ScriptedClient {
	argsBytes, _ := json.Marshal(map[string]interface{}{
		"query":       query,
		"max_results": maxResults,
	})
	return mocks.NewScriptedClient(
		mocks.ToolCallReply(
			"plan-search",
			mocks.ToolCall("call_search_1", "search", string(argsBytes)),
		),
		mocks.ScriptedRule{
			Name: "summarize-search-results",
			Respond: func(_ context.Context, req *llm.CompletionRequest) (mocks.ScriptedReply, error) {
				toolMsg := lastToolMessage(req.Messages)
				return mocks.ScriptedReply{
					Text: formatSummaryFromToolOutput(query, toolMsg),
				}, nil
			},
		},
	)
}

func lastToolMessage(msgs []llm.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "tool" {
			return msgs[i].Content
		}
	}
	return ""
}

func formatSummaryFromToolOutput(query, toolContent string) string {
	var results []coresearch.SearchResult
	if err := json.Unmarshal([]byte(toolContent), &results); err != nil || len(results) == 0 {
		trimmed := strings.TrimSpace(toolContent)
		if runes := []rune(trimmed); len(runes) > 400 {
			trimmed = string(runes[:400]) + "..."
		}
		return fmt.Sprintf("Searched SearXNG for %q. Raw tool output:\n%s", query, trimmed)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Based on %d SearXNG results for %q:\n", len(results), query)
	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s (%s)\n   %s\n", i+1, r.Title, r.Source, r.URL)
		if snippet := strings.TrimSpace(r.Snippet); snippet != "" {
			if runes := []rune(snippet); len(runes) > 140 {
				snippet = string(runes[:140]) + "..."
			}
			fmt.Fprintf(&b, "   %s\n", snippet)
		}
	}
	return b.String()
}

func runSearchAgent(ctx context.Context, client llm.Client, searxURL string, engines []string, query string) (string, []string, error) {
	engine, err := contribsearch.NewSearXNGEngine(contribsearch.SearXNGConfig{
		BaseURL: searxURL,
		Engines: engines,
	})
	if err != nil {
		return "", nil, err
	}
	searchTool := coresearch.NewSearchTool(engine)

	var (
		mu         sync.Mutex
		toolEvents []string
	)
	obs := observe.ObserverFunc(func(_ context.Context, ev observe.Event) {
		mu.Lock()
		defer mu.Unlock()
		line := fmt.Sprintf("type=%s op=%s duration=%s", ev.Type, ev.OperationKey, ev.Duration.Round(time.Millisecond))
		if ev.ErrorKind != "" {
			line += " error_kind=" + ev.ErrorKind
		}
		toolEvents = append(toolEvents, line)
	})

	scope, err := execution.NewScope(execution.Config{
		RunID:    "searxng-agent-demo",
		Observer: obs,
	})
	if err != nil {
		return "", nil, err
	}
	runCtx, cancelScope, err := scope.Bind(ctx)
	if err != nil {
		return "", nil, err
	}
	defer cancelScope()

	agent, err := builder.Build(runCtx, builder.Spec{
		Client: client,
		SystemPrompt: "You are a helpful research assistant. Always use the search tool to find up-to-date information " +
			"and cite result URLs in your final answer.",
		Tools: []interfaces.Tool{searchTool},
		// 宿主确认搜索只读；登记会整体替换工具自述，外部内容标记须一并写上
		ToolOverrides: map[string]tools.MetadataOverride{searchTool.Name(): {Danger: interfaces.DangerLow, ReadOnly: true, UntrustedOutput: true}},
		Loop: builder.LoopConfig{
			MaxIterations: 4,
			Timeout:       30 * time.Second,
		},
	})
	if err != nil {
		return "", nil, err
	}

	out, err := agent.AsRunnable().Invoke(runCtx, query)
	if err != nil {
		return "", nil, err
	}
	mu.Lock()
	snapshot := append([]string(nil), toolEvents...)
	mu.Unlock()
	if out == nil {
		return "", snapshot, nil
	}
	return fmt.Sprint(out.Result), snapshot, nil
}
