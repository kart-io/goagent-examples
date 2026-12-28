package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kart-io/goagent-harness/preset"
	"github.com/stretchr/testify/require"
)

func TestTightenNeedsNoGrantAndDenyTakesEffect(t *testing.T) {
	root := t.TempDir()
	rep, err := runTighten(context.Background(), root)
	require.NoError(t, err)
	// 只读沙箱只装配读取类工具：没有写入与命令。
	require.ElementsMatch(t, []string{"glob", "grep", "read_file"}, rep.Tools)
	require.Equal(t, []string{"read_file"}, rep.Called)
	require.Equal(t, []string{"grep"}, rep.Rejected, "项目层 deny 规则应拒绝 grep")
	require.EqualValues(t, 3, rep.ModelCalls)
	require.Contains(t, rep.Answer, "合计 12")
	require.Contains(t, rep.Dump, "project", "合并结果应标出项目层来源")
	got, err := os.ReadFile(filepath.Join(root, "notes.txt"))
	require.NoError(t, err)
	require.Equal(t, "东区库存 5，西区库存 7。\n", string(got))
}

func TestAssemblyDigestStableForSameRootAndChangesWithConfig(t *testing.T) {
	root := t.TempDir()
	a, err := runTighten(context.Background(), root)
	require.NoError(t, err)
	b, err := runTighten(context.Background(), root)
	require.NoError(t, err)
	require.Equal(t, a.Digest, b.Digest, "同一目录、同样配置重复装配，清单摘要应一致")

	require.NoError(t, os.WriteFile(filepath.Join(root, ".goagent", "agents.yml"),
		[]byte("presets:\n  - id: reader\n    components:\n      - id: repo-rules\n        use: permissions\n        config: {rules: [{tool: glob, decision: deny}]}\n"), 0o644))
	asm, _, err := assemble(context.Background(), root, &preset.MemoryTrustStore{}, nil, nil)
	require.NoError(t, err)
	defer func() { _ = asm.Close() }()
	require.NotEqual(t, a.Digest, asm.Manifest.Digest(), "规则变化后清单摘要应变化")
}

func TestExpandRequiresGrantBoundToConfig(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	trust := &preset.MemoryTrustStore{}

	need, err := expandRequired(ctx, root, trust)
	require.NoError(t, err)
	require.NotNil(t, need, "allow 规则是扩权项，授权前必须被拒绝")
	require.Len(t, need.Items, 1)
	require.Contains(t, need.Items[0].String(), "glob")

	require.NoError(t, trust.Grant(need.Root, need.Digest))
	again, err := expandRequired(ctx, root, trust)
	require.NoError(t, err)
	require.Nil(t, again, "授权后应装配成功")

	// 授权绑定扩权项摘要：规则换成另一个工具后须重新授权。
	require.NoError(t, os.WriteFile(filepath.Join(root, ".goagent", "agents.yml"),
		[]byte("presets:\n  - id: reader\n    components:\n      - id: repo-rules\n        use: permissions\n        config: {rules: [{tool: grep, decision: allow}]}\n"), 0o644))
	asm, _, err := assemble(ctx, root, trust, nil, nil)
	if asm != nil {
		_ = asm.Close()
	}
	var need2 *preset.TrustRequiredError
	require.ErrorAs(t, err, &need2)
	require.NotEqual(t, need.Digest, need2.Digest)
}

func TestNilTrustStoreRejectsExpansion(t *testing.T) {
	root := t.TempDir()
	need, err := expandRequired(context.Background(), root, nil)
	require.NoError(t, err)
	require.NotNil(t, need, "未提供 TrustStore 时扩权项一律拒绝")
}
