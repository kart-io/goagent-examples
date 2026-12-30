// Package livecase 收纳真实模型编排案例共用的宿主侧辅助函数。
package livecase

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/kart-io/goagent/codec/json"

	"github.com/kart-io/goagent/builder"
	"github.com/kart-io/goagent/core"
	"github.com/kart-io/goagent/interfaces"
	"github.com/kart-io/goagent/tools"
)

// DispatchTools 让工具经过 Dispatcher：获得 Schema 校验、调用日志与回放。
// 返回顺序与输入一致，便于宿主控制工具在提示中的排列。
// readOnly 是宿主确认只读的工具名：调用中途崩溃后可直接重跑；其余工具留下的未决调用交宿主处理。
func DispatchTools(ts []interfaces.Tool, readOnly ...string) ([]interfaces.Tool, error) {
	reg := tools.NewRegistry()
	for _, t := range ts {
		if err := reg.Register(t); err != nil {
			return nil, err
		}
	}
	confirmed := map[string]tools.MetadataOverride{}
	for _, t := range ts {
		if slices.Contains(readOnly, t.Name()) {
			// 登记会整体替换自述，外部内容标记须沿用
			confirmed[t.Name()] = tools.MetadataOverride{Danger: interfaces.DangerLow, ReadOnly: true, UntrustedOutput: interfaces.DescribeTool(t).UntrustedOutput}
		}
	}
	d, err := tools.NewDispatcher(reg, tools.DispatchConfig{MaxConcurrency: 1, MetadataOverrides: confirmed})
	if err != nil {
		return nil, err
	}
	byName := map[string]interfaces.Tool{}
	for _, t := range d.Tools() {
		byName[t.Name()] = t
	}
	out := make([]interfaces.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, byName[t.Name()])
	}
	return out, nil
}

// InSession 让子 Agent 在自己的会话中运行。Agent 终身绑定构建时的会话，而工具调用的 ctx 带着父会话，
// 直接执行会报会话冲突；sessionID 须与子 Agent 的 Identity.SessionID 一致。
func InSession(sessionID string, agent *builder.ConfigurableAgent) core.Runnable[any, *builder.AgentOutput] {
	return core.NewRunnableFunc(func(ctx context.Context, in any) (*builder.AgentOutput, error) {
		return agent.AsRunnable().Invoke(tools.WithSessionID(ctx, sessionID), in)
	})
}

var conclusion = regexp.MustCompile(`结论[:：]\s*(\S+?)(?:[\s，。,.;；（(]|$)`)

// Decision 从模型回答中取出“结论：X”，且 X 必须在允许集合内。
// 模型输出不可信，取不到合法结论就报错，不猜测。
func Decision(answer string, allowed ...string) (string, error) {
	m := conclusion.FindStringSubmatch(answer)
	if m == nil {
		return "", fmt.Errorf("回答缺少“结论：”行")
	}
	got := strings.Trim(m[1], "*`")
	for _, a := range allowed {
		if got == a {
			return got, nil
		}
	}
	return "", fmt.Errorf("结论 %q 不在允许值 %v 中", got, allowed)
}

// ChildExit 是子进程约定的退出码，用来区分“按计划结束或崩溃”与测试框架自身的失败。
const ChildExit = 86

// ExitWithResult 由子进程调用：输出 RESULT=<json> 后以 ChildExit 退出。
func ExitWithResult(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("\nRESULT=%s\n", data)
	os.Exit(ChildExit)
}
