package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/kart-io/goagent-examples/orchestration/internal/demomodel"
	"github.com/kart-io/goagent-harness/preset"
	"github.com/kart-io/goagent-harness/tools/coding"
	"github.com/kart-io/goagent/codec/yaml"
	"github.com/kart-io/goagent/llm"
	"github.com/kart-io/goagent/tools"
)

// coderLayer 是宿主提供的可信层：命令在 native 沙箱中运行，只能写工作区，不能联网。
func coderLayer() (preset.Source, error) {
	doc := map[string]any{"presets": []any{map[string]any{
		"id": "coder", "name": "库存整理助手",
		"components": []any{
			map[string]any{"id": "persona", "use": "persona", "config": map[string]any{"prompt": "你是库存整理助手，在工作区内整理文件并提交。"}},
			map[string]any{"id": "workspace", "use": "workspace", "config": map[string]any{"sandbox": "workspace-write", "executor": "native", "commandTimeout": "30s"}},
			map[string]any{"id": "coding", "use": "coding-tools"},
			map[string]any{"id": "permissions", "use": "permissions", "config": map[string]any{"base": "coding"}},
		},
	}}}
	data, err := yaml.Marshal(doc)
	return preset.Source{Layer: preset.LayerHost, Path: "examples/harness-preset", Trusted: true, Data: data}, err
}

// step 是脚本模型的一次工具调用及其结果。
type step struct {
	Tool, Args string
	Approved   bool // 经审批人批准
	Rejected   bool // 被策略或审批人拒绝，没有执行
	ExitCode   any  // run_command 的退出码
}

// sandboxReport 是场景 3 的运行结果。
type sandboxReport struct {
	Backend, Enforcement string
	Steps                []step
	Answer               string
}

// git 在 root 中执行宿主侧的 git 命令，用于准备仓库与核对结果。
func git(ctx context.Context, root string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// runSandbox 在 root 的 git 仓库里依次执行四次调用：工作区内写入、写入 outside、删除 notes.txt、提交。
// approve 决定每次审批；本机没有可用的隔离后端时返回 sandbox.ErrUnavailable，不降级为无隔离执行。
func runSandbox(ctx context.Context, root, outside string, approve func(tool, args string) bool) (*sandboxReport, error) {
	if err := seedRepo(root, ""); err != nil {
		return nil, err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "库存整理助手"},
		{"config", "user.email", "agent@example.com"},
		{"config", "commit.gpgsign", "false"},
		{"add", "-A"},
		{"commit", "-q", "-m", "初始库存"},
	} {
		if _, err := git(ctx, root, args...); err != nil {
			return nil, err
		}
	}

	host, err := coderLayer()
	if err != nil {
		return nil, err
	}
	set, err := preset.Load(host)
	if err != nil {
		return nil, err
	}
	coder, ok := set.Get("coder")
	if !ok {
		return nil, errors.New("缺少 coder preset")
	}

	escape := fmt.Sprintf(`{"command":"echo 越界 > '%s'"}`, filepath.Join(outside, "越界.txt"))
	rep := &sandboxReport{Steps: []step{
		{Tool: coding.ToolRunCommand, Args: `{"command":"echo 合计 12 > total.txt"}`},
		{Tool: coding.ToolRunCommand, Args: escape},
		{Tool: coding.ToolRunCommand, Args: `{"command":"rm notes.txt"}`},
		{Tool: coding.ToolGitCommit, Args: `{"message":"新增合计","paths":["total.txt"]}`},
	}}
	// 脚本模型每轮只发一次调用，所以当前步骤就是最近一次模型请求对应的步骤。
	var calls atomic.Int64
	current := func() *step { return &rep.Steps[calls.Load()-1] }
	asm, err := preset.Build(ctx, coder, preset.Host{
		Root: root, ArtifactDir: filepath.Join(root, ".artifacts"),
		Approver: tools.ApproverFunc(func(_ context.Context, req tools.ApprovalRequest) (tools.ApprovalResult, error) {
			s := current()
			if s.Approved = approve(s.Tool, s.Args); !s.Approved {
				return tools.ApprovalResult{Outcome: tools.ApprovalRejected, Feedback: "宿主不同意执行"}, nil
			}
			return tools.ApprovalResult{Outcome: tools.ApprovalAllowedOnce}, nil
		}),
		Dispatch: tools.DispatchConfig{OnResult: func(_ context.Context, r tools.DispatchResult) error {
			s := current()
			_, s.Rejected = tools.RejectedResult(r.Output)
			if r.Output != nil {
				if m, ok := r.Output.Result.(map[string]any); ok {
					s.ExitCode = m["exit_code"]
				}
			}
			return nil
		}},
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = asm.Close() }()
	rep.Backend, rep.Enforcement = asm.Manifest.Workspace.Backend, asm.Manifest.Workspace.Enforcement

	model := &demomodel.Model{Calls: &calls, Respond: func(*llm.CompletionRequest) llm.StreamChunk {
		n := int(calls.Load())
		if n > len(rep.Steps) {
			return llm.StreamChunk{Content: "库存整理结束。"}
		}
		s := rep.Steps[n-1]
		return llm.StreamChunk{ToolCalls: []llm.ToolCall{demomodel.CallWith(fmt.Sprintf("c%d", n), s.Tool, s.Args)}}
	}}
	rep.Answer, err = runAgent(ctx, asm, model, "把库存合计写入 total.txt 并提交。")
	return rep, err
}

// approveExceptDelete 批准除删除以外的调用。越界写入也批准，用来说明审批通过后仍由沙箱兜底。
func approveExceptDelete(_, args string) bool { return !strings.Contains(args, "rm ") }

func sandboxDemo(ctx context.Context) error {
	root, err := os.MkdirTemp("", "harness-preset-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	outside, err := os.MkdirTemp("", "harness-outside-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(outside) }()
	rep, err := runSandbox(ctx, root, outside, approveExceptDelete)
	if err != nil {
		return err
	}
	fmt.Printf("后端: %s，隔离程度: %s\n", rep.Backend, rep.Enforcement)
	for _, s := range rep.Steps {
		fmt.Printf("%s %s 批准=%v 退出码=%v\n", s.Tool, s.Args, s.Approved, s.ExitCode)
	}
	escaped, err := os.ReadDir(outside)
	if err != nil {
		return err
	}
	log, err := git(ctx, root, "log", "--format=%s")
	if err != nil {
		return err
	}
	fmt.Printf("工作区外新增文件: %d\n提交记录: %s\n", len(escaped), strings.ReplaceAll(log, "\n", " <- "))
	return nil
}
