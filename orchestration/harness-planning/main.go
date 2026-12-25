// harness-planning 演示 goagent-harness 的 planning：计划确认门、证据引用与持久恢复。
// 全部组件为离线脚本，不调用模型；通过只说明控制契约成立，不代表模型质量。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	p "github.com/kart-io/goagent-harness/planning"
	"github.com/kart-io/goagent/codec/json"
	"github.com/kart-io/goagent/core/budget"
	"github.com/kart-io/goagent/core/durable"
	"github.com/kart-io/goagent/execution"
	"github.com/kart-io/goagent/workflow"
)

const runID = "harness-planning-example"

// run 在 dir 的文件存储上运行一次；key 非空时回答该等待点，否则从头开始。
func run(ctx context.Context, dir, key string, answer json.RawMessage) (*workflow.GraphSnapshot[p.State], error) {
	initial, cfg, deps, err := scenario()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	store, err := durable.NewFileStore(dir)
	if err != nil {
		return nil, err
	}
	controller, err := budget.NewDurable(budget.Config{
		RootKey: runID, Version: "example-budget-v1", TokenPolicyVersion: "example-token-v1",
		MaxModelRequests: 8, MaxReservedTokens: 4096, MaxToolCalls: 8, MaxAgentCalls: 8,
	}, store)
	if err != nil {
		return nil, err
	}
	scope, err := execution.NewScope(execution.Config{RunID: runID, SessionID: runID, Journal: store, Budget: controller})
	if err != nil {
		return nil, err
	}
	ctx, stop, err := scope.Bind(ctx)
	if err != nil {
		return nil, err
	}
	defer stop()
	graph, err := p.NewGraph(cfg, deps)
	if err != nil {
		return nil, err
	}
	dc, err := p.DurableConfig(cfg, deps, store)
	if err != nil {
		return nil, err
	}
	g, err := graph.CompileDurable(ctx, dc)
	if err != nil {
		return nil, err
	}
	if key != "" {
		return g.Resume(ctx, runID, workflow.ResumeRequest{Key: key, Input: answer})
	}
	initial, err = p.PrepareInitialState(initial, cfg)
	if err != nil {
		return nil, err
	}
	return g.Run(ctx, runID, initial, "")
}

func main() {
	if err := cli(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func cli() error {
	dir := flag.String("state-dir", "", "检查点目录（必填，一个目录对应一次运行）")
	key := flag.String("resume-key", "", "等待中的运行打印的中断键")
	answer := flag.String("answer", "", "回答该中断键的 JSON")
	flag.Parse()
	if *dir == "" || flag.NArg() != 0 || (*key == "") != (*answer == "") {
		return errors.New("须提供 -state-dir；回答等待点时 -resume-key 与 -answer 同时提供")
	}
	snap, err := run(context.Background(), *dir, *key, json.RawMessage(*answer))
	if err != nil && (!errors.Is(err, durable.ErrApprovalRequired) || snap == nil || !snap.Waiting) {
		return err
	}
	var out any = snap.State
	if snap.Waiting {
		out = struct {
			Status     string                    `json:"status"`
			Interrupts []workflow.InterruptPoint `json:"interrupts"`
		}{"waiting", snap.Interrupts}
	}
	raw, err := json.Marshal(out, json.Indent("  "))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, string(raw))
	return err
}
