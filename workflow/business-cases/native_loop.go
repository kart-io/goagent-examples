package main

import (
	"context"
	"fmt"

	"github.com/kart-io/goagent/builder"
	"github.com/kart-io/goagent/constants"
	"github.com/kart-io/goagent/core/durable"
	"github.com/kart-io/goagent/interfaces"
	"github.com/kart-io/goagent/llm"
	"github.com/kart-io/goagent/tools"
	"github.com/kart-io/goagent/workflow"
)

// nativeLoopGraph demonstrates two effects inside ONE durable agent node.
// Only local receipts are written. Production destinations must atomically
// deduplicate the child ExecutionKey with their business effect.
func nativeLoopGraph(ctx context.Context, store durable.Store, b *demoBackend, client llm.ToolStreamClient, version string, before func(string) error) (*workflow.DurableGraph[string], error) {
	registry := tools.NewRegistry()
	for _, stage := range []string{"A", "B"} {
		tool := tools.NewBaseTool("record_"+stage, "Write local simulated receipt for stage "+stage, fmt.Sprintf(`{"type":"object","properties":{"stage":{"type":"string","enum":[%q]}},"required":["stage"],"additionalProperties":false}`, stage), func(ctx context.Context, in *interfaces.ToolInput) (*interfaces.ToolOutput, error) {
			if in.ExecutionKey == "" || in.ExecutionKey != durable.ExecutionKey(ctx) {
				return nil, fmt.Errorf("missing child execution key")
			}
			if before != nil {
				if err := before(stage); err != nil {
					return nil, err
				}
			}
			// Deduplicate by the child key, not just stage, so unstable keys would
			// create extra records and be detected by the recovery test.
			record, err := b.record(ctx, "native", in.ExecutionKey, stage)
			if err != nil {
				return nil, err
			}
			return &interfaces.ToolOutput{Success: true, Result: record.Receipt}, nil
		})
		if err := registry.Register(idempotentTool{tool}); err != nil {
			return nil, err
		}
	}
	dispatch, err := tools.NewDispatcher(registry, tools.DispatchConfig{})
	if err != nil {
		return nil, err
	}
	// 两个效果有先后依赖，恢复测试也按 A→B 的顺序注入崩溃，所以关闭同轮并发。
	agent, err := builder.Build(ctx, builder.Spec{
		Client:       client,
		SystemPrompt: `You are testing a local simulated workflow. Call record_A once, then record_B once. Arguments must be exactly {"stage":"A"} for record_A and {"stage":"B"} for record_B. You may request both tools in the same turn in A,B order. After receiving both receipts, answer briefly with both exact receipt strings. Do not call a completed tool again. No external effects are available.`,
		Identity:     builder.IdentityConfig{DurableScope: "native-loop"},
		Tools:        dispatch.Tools(),
		Loop:         builder.LoopConfig{ParallelToolCalls: 1, MaxIterations: 4, Timeout: 4 * modelTimeout},
		Model:        builder.ModelConfig{MaxTokens: modelMaxTokens},
	})
	if err != nil {
		return nil, err
	}
	node, err := workflow.Adapt(agent.AsRunnable(), func(s string) (any, error) { return s, nil }, func(_ string, out *builder.AgentOutput) (string, error) { return fmt.Sprint(out.Result), nil })
	if err != nil {
		return nil, err
	}
	graph := workflow.NewGraph[string]()
	if err = graph.AddRunnable("agent", node); err != nil {
		return nil, err
	}
	if err = graph.AddEdge(constants.WorkflowStart, "agent"); err != nil {
		return nil, err
	}
	if err = graph.AddEdge("agent", constants.WorkflowEnd); err != nil {
		return nil, err
	}
	return graph.CompileDurable(ctx, workflow.DurableConfig{Store: store, Version: "native-loop-v3/" + version})
}

// idempotentTool 声明中断后可重跑：record 按子执行键去重，重复执行不会多写回执。
// 写工具默认不重跑中断的调用，未声明时崩溃恢复会停在宿主核对。
type idempotentTool struct{ *tools.BaseTool }

func (idempotentTool) DurableOperationPolicy() durable.OperationPolicy {
	return durable.OperationPolicy{MaxAttempts: 2, RetryFailed: true, RetryInterrupted: true}
}
