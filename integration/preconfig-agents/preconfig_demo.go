package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/kart-io/goagent/builder"
	shared "github.com/kart-io/goagent/constants"
	"github.com/kart-io/goagent/core/middleware"
	agentErrors "github.com/kart-io/goagent/errors"
	"github.com/kart-io/goagent/interfaces"
	"github.com/kart-io/goagent/llm"
)

// MockLLMClient implements a simple mock LLM client for demonstration
type MockLLMClient struct {
	provider string
}

func NewMockLLMClient() *MockLLMClient {
	return &MockLLMClient{
		provider: "mock",
	}
}

func (m *MockLLMClient) Complete(ctx context.Context, req *llm.CompletionRequest) (*llm.CompletionResponse, error) {
	// Simulate LLM response based on request
	response := "This is a mock response from the LLM."

	// Customize response based on message content
	if len(req.Messages) > 0 {
		lastMsg := req.Messages[len(req.Messages)-1]
		response = fmt.Sprintf("Mock LLM response to: %s", lastMsg.Content)
	}

	return &llm.CompletionResponse{
		Content:    response,
		Model:      "mock-model",
		TokensUsed: 50,
		Provider:   m.provider,
	}, nil
}

// CompleteStream 把 Complete 的结果作为一个增量块返回，满足 Builder 对流式客户端的要求
func (m *MockLLMClient) CompleteStream(ctx context.Context, req *llm.CompletionRequest) (<-chan *llm.StreamChunk, error) {
	resp, err := m.Complete(ctx, req)
	if err != nil {
		return nil, err
	}
	stream := make(chan *llm.StreamChunk, 2)
	stream <- &llm.StreamChunk{Delta: resp.Content, Content: resp.Content}
	stream <- &llm.StreamChunk{Content: resp.Content, FinishReason: "stop", Done: true, Usage: &llm.Usage{TotalTokens: resp.TokensUsed}}
	close(stream)
	return stream, nil
}

// CompleteToolsStream 不发起工具调用，直接回答
func (m *MockLLMClient) CompleteToolsStream(ctx context.Context, req *llm.CompletionRequest, _ []interfaces.Tool) (<-chan *llm.StreamChunk, error) {
	return m.CompleteStream(ctx, req)
}

func (m *MockLLMClient) Provider() shared.Provider {
	return shared.ProviderCustom
}

func main() {
	fmt.Println("=== Pre-configured Agent Templates Demo ===")

	// Create a mock LLM client for demonstration
	llmClient := NewMockLLMClient()
	ctx := context.Background()

	// 1. Analysis Agent Demo
	fmt.Println("1. Analysis Agent")
	fmt.Println("   Optimized for data analysis and report generation")
	fmt.Println("   - Temperature: 0.1 (very consistent)")
	fmt.Println("   - MaxIterations: 20 (extended reasoning)")
	demoAnalysisAgent(ctx, llmClient)
	fmt.Println()

	// 2. Workflow Agent Demo
	fmt.Println("2. Workflow Agent")
	fmt.Println("   Optimized for multi-step workflow orchestration")
	fmt.Println("   - MaxIterations: 15")
	demoWorkflowAgent(ctx, llmClient)
	fmt.Println()

	// 3. Monitoring Agent Demo
	fmt.Println("3. Monitoring Agent")
	fmt.Println("   Optimized for continuous system monitoring")
	fmt.Println("   - MaxIterations: 100 (long-running)")
	fmt.Println("   - Rate limiting enabled (host-implemented middleware)")
	demoMonitoringAgent(ctx, llmClient)
	fmt.Println()

	// 4. Research Agent Demo
	fmt.Println("4. Research Agent")
	fmt.Println("   Optimized for information gathering and synthesis")
	fmt.Println("   - MaxTokens: 4000 (comprehensive reports)")
	fmt.Println("   - Temperature: 0.5 (balanced)")
	demoResearchAgent(ctx, llmClient)
	fmt.Println()

	// 5. Comparison with existing agents
	fmt.Println("5. Other Spec Presets")
	demoExistingAgents(ctx, llmClient)

	fmt.Println("\n=== Demo Complete ===")
}

func demoAnalysisAgent(ctx context.Context, llmClient llm.Client) {
	// Create data source
	dataSource := map[string]interface{}{
		"type":    "sales_data",
		"records": 1000,
		"period":  "Q4 2024",
	}

	// Create analysis agent
	spec := analysisSpec(llmClient, dataSource)
	agent, err := builder.Build(ctx, spec)
	if err != nil {
		log.Printf("   Error creating analysis agent: %v\n", err)
		return
	}

	// Execute analysis
	output, err := agent.AsRunnable().Invoke(ctx, "Analyze Q4 2024 sales trends and identify key insights")
	if err != nil {
		log.Printf("   Error executing analysis: %v\n", err)
		return
	}

	fmt.Printf("   Input: Analyze Q4 2024 sales trends\n")
	fmt.Printf("   Output: %s\n", output.Result)
	fmt.Printf("   Config: Temperature=%.1f, MaxIterations=%d\n",
		spec.Model.Temperature, spec.Loop.MaxIterations)
}

func demoWorkflowAgent(ctx context.Context, llmClient llm.Client) {
	// Create workflow definitions
	workflows := map[string]interface{}{
		"deployment": []string{
			"validate_code",
			"run_tests",
			"build_image",
			"deploy_staging",
			"integration_test",
			"deploy_production",
		},
		"rollback": []string{
			"stop_new_deployment",
			"restore_previous_version",
			"verify_health",
		},
	}

	// Create workflow agent
	agent, err := builder.Build(ctx, workflowSpec(llmClient, workflows))
	if err != nil {
		log.Printf("   Error creating workflow agent: %v\n", err)
		return
	}

	// Execute workflow
	input := map[string]interface{}{
		"workflow": "deployment",
		"target":   "production",
		"version":  "v2.3.0",
	}

	output, err := agent.AsRunnable().Invoke(ctx, input)
	if err != nil {
		log.Printf("   Error executing workflow: %v\n", err)
		return
	}

	fmt.Printf("   Input: Execute deployment workflow for v2.3.0\n")
	fmt.Printf("   Output: %s\n", output.Result)
}

func demoMonitoringAgent(ctx context.Context, llmClient llm.Client) {
	checkInterval := 30 * time.Second

	// Create monitoring agent
	agent, err := builder.Build(ctx, monitoringSpec(llmClient, checkInterval))
	if err != nil {
		log.Printf("   Error creating monitoring agent: %v\n", err)
		return
	}

	// Simulate monitoring check
	metrics := map[string]interface{}{
		"cpu_usage":    75.5,
		"memory_usage": 82.3,
		"disk_usage":   45.0,
		"requests_sec": 1250,
		"error_rate":   0.02,
	}

	input := map[string]interface{}{
		"metrics":   metrics,
		"threshold": "check for anomalies",
	}

	output, err := agent.AsRunnable().Invoke(ctx, input)
	if err != nil {
		log.Printf("   Error executing monitoring: %v\n", err)
		return
	}

	fmt.Printf("   Input: Check system metrics\n")
	fmt.Printf("   Metrics: CPU=%.1f%%, Memory=%.1f%%, ErrorRate=%.2f%%\n",
		metrics["cpu_usage"], metrics["memory_usage"], metrics["error_rate"].(float64)*100)
	fmt.Printf("   Output: %s\n", output.Result)
}

func demoResearchAgent(ctx context.Context, llmClient llm.Client) {
	// Define research sources
	sources := []string{
		"https://arxiv.org/cs/AI",
		"https://scholar.google.com",
		"https://paperswithcode.com",
		"https://huggingface.co/papers",
	}

	// Create research agent
	agent, err := builder.Build(ctx, researchSpec(llmClient, sources))
	if err != nil {
		log.Printf("   Error creating research agent: %v\n", err)
		return
	}

	// Execute research
	query := "Latest developments in Large Language Models for 2024"
	output, err := agent.AsRunnable().Invoke(ctx, query)
	if err != nil {
		log.Printf("   Error executing research: %v\n", err)
		return
	}

	fmt.Printf("   Input: %s\n", query)
	fmt.Printf("   Sources: %d configured\n", len(sources))
	fmt.Printf("   Output: %s\n", output.Result)
}

func demoExistingAgents(ctx context.Context, llmClient llm.Client) {
	fmt.Println("   Specs assembled explicitly and passed to builder.Build:")

	// Quick
	fmt.Println("\n   a) Quick - Simple agent with minimal config")
	quickCfg := baseSpec(llmClient)
	quickCfg.SystemPrompt = "You are a helpful assistant"
	quickAgent, err := builder.Build(ctx, quickCfg)
	if err != nil {
		log.Printf("      Error creating quick agent: %v\n", err)
		return
	}
	quickOutput, err := quickAgent.AsRunnable().Invoke(ctx, "Hello!")
	if err != nil {
		log.Printf("      Error executing quick agent: %v\n", err)
		return
	}
	fmt.Printf("      Output: %s\n", quickOutput.Result)

	// RAG
	fmt.Println("\n   b) RAG - Retrieval-Augmented Generation")
	ragCfg := ragSpec(llmClient)
	if _, err := builder.Build(ctx, ragCfg); err != nil {
		log.Printf("      Error creating RAG agent: %v\n", err)
		return
	}
	fmt.Printf("      Temperature: %.1f (optimized for accuracy)\n", ragCfg.Model.Temperature)
	fmt.Printf("      MaxTokens: %d\n", ragCfg.Model.MaxTokens)

	// Chat
	fmt.Println("\n   c) Chat - Conversational chatbot")
	chatCfg := chatSpec(llmClient, "Alice")
	if _, err := builder.Build(ctx, chatCfg); err != nil {
		log.Printf("      Error creating chat agent: %v\n", err)
		return
	}
	fmt.Printf("      User: %s\n", chatCfg.Metadata["user_name"])
	fmt.Printf("      Temperature: %.1f (more conversational)\n", chatCfg.Model.Temperature)

	fmt.Println("\n   All specs demonstrate different optimization patterns!")
}

// Spec 不填默认上限，各场景共用这组基线。
const (
	defaultMaxIterations = 10
	defaultTimeout       = 5 * time.Minute
)

// baseSpec 带上基线上限，各场景 Spec 在此基础上覆盖。
func baseSpec(llmClient llm.Client) builder.Spec {
	return builder.Spec{
		Client: llmClient,
		Loop: builder.LoopConfig{
			MaxIterations: defaultMaxIterations,
			Timeout:       defaultTimeout,
		},
	}
}

func analysisSpec(llmClient llm.Client, dataSource interface{}) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = "You are a data analysis expert. Analyze data thoroughly and provide structured, accurate insights."
	spec.Model.Temperature = 0.1
	spec.Model.TemperatureSet = true
	spec.Loop.MaxIterations = 20
	spec.Middleware = []middleware.Middleware{
		middleware.NewTimingMiddleware(),
		middleware.NewMiddlewareFunc("transform", nil, func(_ context.Context, resp *middleware.MiddlewareResponse) (*middleware.MiddlewareResponse, error) {
			if resp.Error == nil {
				resp.Output = map[string]interface{}{"analysis": resp.Output, "timestamp": time.Now()}
			}
			return resp, nil
		}, nil),
	}
	spec.Metadata = map[string]any{
		"type":             "analysis",
		"data_source_type": fmt.Sprintf("%T", dataSource),
		"data_source":      dataSource,
	}
	return spec
}

func workflowSpec(llmClient llm.Client, workflows map[string]interface{}) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = "You are a workflow orchestrator. Execute tasks systematically, validate results, and handle errors gracefully."
	spec.Loop.MaxIterations = 15
	spec.Middleware = []middleware.Middleware{
		middleware.NewLoggingMiddleware(nil),
		// 校验排在熔断前：被拒的非法输入不计入熔断失败次数。
		middleware.NewMiddlewareFunc("validation", func(_ context.Context, req *middleware.MiddlewareRequest) (*middleware.MiddlewareRequest, error) {
			if req.Input == nil {
				return nil, agentErrors.New(agentErrors.KindInvalidInput, "workflow input cannot be nil")
			}
			return req, nil
		}, nil, nil),
		newCircuitBreaker(5, 30*time.Second),
	}
	spec.Metadata = map[string]any{
		"type":      "workflow",
		"workflows": workflows,
	}
	return spec
}

func monitoringSpec(llmClient llm.Client, checkInterval time.Duration) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = "You are a system monitoring expert. Observe metrics, detect anomalies, and alert on issues promptly."
	spec.Loop.MaxIterations = 100
	spec.Model.Temperature = 0.3
	spec.Model.TemperatureSet = true
	spec.Middleware = []middleware.Middleware{
		newRateLimiter(60, time.Minute),
		middleware.NewTimingMiddleware(),
	}
	spec.Metadata = map[string]any{
		"type":           "monitoring",
		"check_interval": checkInterval.String(),
	}
	return spec
}

func researchSpec(llmClient llm.Client, sources []string) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = "You are a research expert. Gather information from multiple sources, synthesize findings, and provide comprehensive, well-cited reports."
	spec.Model.MaxTokens = 4000
	spec.Model.Temperature = 0.5
	spec.Model.TemperatureSet = true
	spec.Loop.MaxIterations = 15
	spec.Middleware = []middleware.Middleware{middleware.NewTimingMiddleware()}
	spec.Metadata = map[string]any{
		"type":          "research",
		"sources_count": len(sources),
		"sources":       sources,
	}
	return spec
}

func ragSpec(llmClient llm.Client) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = "You are a helpful assistant. Answer questions based on the provided context."
	spec.Model.MaxTokens = 3000
	spec.Model.Temperature = 0.3
	spec.Model.TemperatureSet = true
	spec.Middleware = []middleware.Middleware{middleware.NewTimingMiddleware()}
	spec.Metadata = map[string]any{"type": "rag"}
	return spec
}

func chatSpec(llmClient llm.Client, userName string) builder.Spec {
	spec := baseSpec(llmClient)
	spec.SystemPrompt = fmt.Sprintf("You are a helpful assistant chatting with %s.", userName)
	spec.Model.Temperature = 0.8
	spec.Model.TemperatureSet = true
	spec.Middleware = []middleware.Middleware{
		newRateLimiter(20, time.Minute),
		middleware.NewMiddlewareFunc("validation", func(_ context.Context, req *middleware.MiddlewareRequest) (*middleware.MiddlewareRequest, error) {
			if len(fmt.Sprintf("%v", req.Input)) > 1000 {
				return nil, agentErrors.New(agentErrors.KindInvalidInput, "chatbot: message too long")
			}
			return req, nil
		}, nil, nil),
	}
	spec.Metadata = map[string]any{
		"type":      "chatbot",
		"user_name": userName,
	}
	return spec
}

// newRateLimiter 做全局固定窗口限流，窗口内超过 maxRequests 次的请求被拒绝。
func newRateLimiter(maxRequests int, window time.Duration) middleware.Middleware {
	var (
		mu    sync.Mutex
		count int
		start time.Time
	)
	return middleware.NewMiddlewareFunc("rate-limiter", func(_ context.Context, req *middleware.MiddlewareRequest) (*middleware.MiddlewareRequest, error) {
		mu.Lock()
		defer mu.Unlock()
		if now := time.Now(); now.Sub(start) > window {
			start, count = now, 0
		}
		if count >= maxRequests {
			return nil, agentErrors.New(agentErrors.KindRateLimited,
				fmt.Sprintf("rate limit exceeded: %d requests in %v", maxRequests, window))
		}
		count++
		return req, nil
	}, nil, nil)
}

// newCircuitBreaker 连续失败 maxFailures 次后熔断，resetTimeout 后放行探测请求。
func newCircuitBreaker(maxFailures int, resetTimeout time.Duration) middleware.Middleware {
	var (
		mu       sync.Mutex
		failures int
		lastFail time.Time
		open     bool
	)
	errOpen := agentErrors.New(agentErrors.KindUnavailable, "circuit breaker is open")
	return middleware.NewMiddlewareFunc("circuit-breaker",
		func(_ context.Context, req *middleware.MiddlewareRequest) (*middleware.MiddlewareRequest, error) {
			mu.Lock()
			defer mu.Unlock()
			if open && time.Since(lastFail) <= resetTimeout {
				return nil, errOpen
			}
			return req, nil
		},
		func(_ context.Context, resp *middleware.MiddlewareResponse) (*middleware.MiddlewareResponse, error) {
			if resp.Error == nil {
				mu.Lock()
				open, failures = false, 0
				mu.Unlock()
			}
			return resp, nil
		},
		func(_ context.Context, err error) error {
			if err == nil || errors.Is(err, errOpen) {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			failures++
			lastFail = time.Now()
			if failures >= maxFailures {
				open = true
			}
			return err
		})
}
