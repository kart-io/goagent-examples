// harness-preset 演示 goagent-harness 的 preset：宿主层（可信）与项目层（不可信）合并、扩权项授权，
// 装配结果接入 builder 运行，以及 native 沙箱中的命令执行与审批。模型是离线脚本，不调用真实模型，也不需要 Docker。
// 通过只说明装配、权限与本机写入隔离的契约成立，不代表模型质量或对恶意代码的隔离强度。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/kart-io/goagent-examples/orchestration/internal/demomodel"
	"github.com/kart-io/goagent-harness/preset"
	"github.com/kart-io/goagent-harness/sandbox"
	"github.com/kart-io/goagent-harness/tools/coding"
	"github.com/kart-io/goagent/builder"
	"github.com/kart-io/goagent/codec/yaml"
	"github.com/kart-io/goagent/llm"
	"github.com/kart-io/goagent/tools"
)

// 项目层配置：只追加一条 deny 规则，是收紧权限，无需授权。
const tightenYAML = `presets:
  - id: reader
    components:
      - id: repo-rules
        use: permissions
        config: {rules: [{tool: grep, decision: deny}]}
`

// 项目层配置：追加 allow 规则，是扩权项，授权前 Build 返回 *preset.TrustRequiredError。
const expandYAML = `presets:
  - id: reader
    components:
      - id: repo-rules
        use: permissions
        config: {rules: [{tool: glob, decision: allow}]}
`

// hostLayer 是宿主提供的可信层：只读工作区的 reader preset。
func hostLayer() (preset.Source, error) {
	doc := map[string]any{"presets": []any{map[string]any{
		"id": "reader", "name": "只读问答助手",
		"components": []any{
			map[string]any{"id": "persona", "use": "persona", "config": map[string]any{"prompt": "你是只读问答助手，只依据仓库内容回答，不修改任何文件。"}},
			// 只读沙箱 + 本地执行器：只提供文件读取类工具，没有命令执行，因此不依赖 Docker 或 bwrap。
			map[string]any{"id": "workspace", "use": "workspace", "config": map[string]any{"sandbox": "read-only", "executor": "local"}},
			map[string]any{"id": "instructions", "use": "instructions"},
			map[string]any{"id": "coding", "use": "coding-tools"},
			map[string]any{"id": "permissions", "use": "permissions", "config": map[string]any{"base": "coding"}},
		},
	}}}
	data, err := yaml.Marshal(doc)
	return preset.Source{Layer: preset.LayerHost, Path: "examples/harness-preset", Trusted: true, Data: data}, err
}

// seedRepo 在 root 写入一个小仓库；projectYAML 非空时写成不可信的项目层配置。
func seedRepo(root, projectYAML string) error {
	files := map[string]string{
		"AGENTS.md": "回答使用中文，引用文件名。\n",
		"notes.txt": "东区库存 5，西区库存 7。\n",
	}
	if projectYAML != "" {
		files[".goagent/agents.yml"] = projectYAML
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// assemble 合并三层配置并装配 reader。userHome 为空，示例不读取本机用户配置。
func assemble(ctx context.Context, root string, trust preset.TrustStore, approver tools.Approver, onResult func(tools.DispatchResult)) (*preset.Assembly, *preset.Set, error) {
	sources, err := preset.FileSources(root, "")
	if err != nil {
		return nil, nil, err
	}
	host, err := hostLayer()
	if err != nil {
		return nil, nil, err
	}
	set, err := preset.Load(append(sources, host)...)
	if err != nil {
		return nil, nil, err
	}
	reader, ok := set.Get("reader")
	if !ok {
		return nil, nil, errors.New("缺少 reader preset")
	}
	cfg := preset.Host{Root: root, ArtifactDir: filepath.Join(root, ".artifacts"), Trust: trust, Approver: approver}
	if onResult != nil {
		cfg.Dispatch = tools.DispatchConfig{OnResult: func(_ context.Context, r tools.DispatchResult) error { onResult(r); return nil }}
	}
	asm, err := preset.Build(ctx, reader, cfg)
	return asm, set, err
}

// scriptedModel 先读 notes.txt，再调用被项目层 deny 规则禁止的 grep，最后给出答复。
func scriptedModel(calls *atomic.Int64) *demomodel.Model {
	return &demomodel.Model{Calls: calls, Respond: func(r *llm.CompletionRequest) llm.StreamChunk {
		switch calls.Load() {
		case 1:
			return llm.StreamChunk{ToolCalls: []llm.ToolCall{demomodel.CallWith("c1", coding.ToolReadFile, `{"path":"notes.txt"}`)}}
		case 2:
			return llm.StreamChunk{ToolCalls: []llm.ToolCall{demomodel.CallWith("c2", coding.ToolGrep, `{"pattern":"库存"}`)}}
		default:
			return llm.StreamChunk{Content: "notes.txt 记录东区库存 5、西区库存 7，合计 12。"}
		}
	}}
}

// runAgent 把装配结果接入 builder，运行一轮并返回答复。
func runAgent(ctx context.Context, asm *preset.Assembly, model llm.Client, question string) (string, error) {
	agent, err := builder.Build(ctx, preset.Configure(builder.Spec{
		Client:   model,
		Identity: builder.IdentityConfig{SessionID: "harness-preset-example"},
		Loop:     builder.LoopConfig{MaxIterations: 6},
	}, asm))
	if err != nil {
		return "", err
	}
	out, err := agent.AsRunnable().Invoke(ctx, question)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(out.Result), nil
}

func main() {
	if err := cli(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// tightenReport 是场景 1 的运行结果。
type tightenReport struct {
	Dump, Digest, Answer string
	Tools                []string // 装配出的工具名
	Called, Rejected     []string // 已执行与被策略拒绝的工具名
	ModelCalls           int64
}

// runTighten 装配带项目层 deny 规则的 reader 并用脚本模型运行一轮。
func runTighten(ctx context.Context, root string) (*tightenReport, error) {
	if err := seedRepo(root, tightenYAML); err != nil {
		return nil, err
	}
	rep := &tightenReport{}
	asm, set, err := assemble(ctx, root, &preset.MemoryTrustStore{}, nil, func(r tools.DispatchResult) {
		if _, ok := tools.RejectedResult(r.Output); ok {
			rep.Rejected = append(rep.Rejected, r.Name)
		} else {
			rep.Called = append(rep.Called, r.Name)
		}
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = asm.Close() }()
	rep.Dump, rep.Digest = set.Dump(), asm.Manifest.Digest()
	for _, t := range asm.Tools {
		rep.Tools = append(rep.Tools, t.Name())
	}
	var calls atomic.Int64
	if rep.Answer, err = runAgent(ctx, asm, scriptedModel(&calls), "东区和西区库存合计多少？"); err != nil {
		return nil, err
	}
	rep.ModelCalls = calls.Load()
	return rep, nil
}

// expandRequired 装配带项目层 allow 规则的 reader，返回授权前的 *TrustRequiredError。
func expandRequired(ctx context.Context, root string, trust preset.TrustStore) (*preset.TrustRequiredError, error) {
	if err := seedRepo(root, expandYAML); err != nil {
		return nil, err
	}
	asm, _, err := assemble(ctx, root, trust, nil, nil)
	if err == nil {
		_ = asm.Close()
		return nil, nil
	}
	var need *preset.TrustRequiredError
	if !errors.As(err, &need) {
		return nil, err
	}
	return need, nil
}

func cli() error {
	ctx := context.Background()

	fmt.Println("== 1. 项目层收紧权限：无需授权 ==")
	root, err := os.MkdirTemp("", "harness-preset-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	rep, err := runTighten(ctx, root)
	if err != nil {
		return err
	}
	fmt.Print(rep.Dump, "\n")
	fmt.Printf("装配清单摘要: %s\n工具: %v\n已执行: %v\n被拒绝: %v\nAgent: %s\n\n", rep.Digest, rep.Tools, rep.Called, rep.Rejected, rep.Answer)

	fmt.Println("== 2. 项目层扩权：授权前拒绝，授权后生效 ==")
	root2, err := os.MkdirTemp("", "harness-preset-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root2) }()
	trust := &preset.MemoryTrustStore{}
	need, err := expandRequired(ctx, root2, trust)
	if err != nil {
		return err
	}
	if need == nil {
		return errors.New("期望需要授权，实际直接装配成功")
	}
	fmt.Println(need.Error())
	if err := trust.Grant(need.Root, need.Digest); err != nil {
		return err
	}
	if need, err = expandRequired(ctx, root2, trust); err != nil || need != nil {
		return fmt.Errorf("授权后仍失败：%v %v", need, err)
	}
	fmt.Println("宿主授权后装配成功")

	fmt.Println("\n== 3. 命令沙箱与审批 ==")
	if err := sandboxDemo(ctx); errors.Is(err, sandbox.ErrUnavailable) {
		// 没有隔离后端就不执行命令，不降级为无隔离运行。
		fmt.Println("跳过：本机没有可用的隔离后端：", err)
	} else if err != nil {
		return err
	}
	return nil
}
