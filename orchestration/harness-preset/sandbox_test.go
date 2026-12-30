package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kart-io/goagent-harness/sandbox"
	"github.com/kart-io/goagent-harness/tools/coding"
	"github.com/kart-io/goagent/codec/json"
	"github.com/stretchr/testify/require"
)

// runSandboxTest 在没有隔离后端的机器上跳过；CI 设 HARNESS_REQUIRE_SANDBOX=1，此时缺少后端算失败。
func runSandboxTest(t *testing.T, root, outside string, approve func(tool, args string) bool) *sandboxReport {
	t.Helper()
	rep, err := runSandbox(context.Background(), root, outside, approve)
	if errors.Is(err, sandbox.ErrUnavailable) && os.Getenv("HARNESS_REQUIRE_SANDBOX") != "1" {
		t.Skipf("本机没有可用的隔离后端：%v", err)
	}
	require.NoError(t, err)
	t.Logf("后端 %s，隔离程度 %s", rep.Backend, rep.Enforcement)
	return rep
}

func TestSandboxConfinesApprovedCommands(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	rep := runSandboxTest(t, root, outside, approveExceptDelete)
	require.Contains(t, []string{"full", "partial"}, rep.Enforcement)
	inside, escape, remove, commit := rep.Steps[0], rep.Steps[1], rep.Steps[2], rep.Steps[3]

	require.True(t, inside.Approved)
	require.Equal(t, 0, inside.ExitCode)
	got, err := os.ReadFile(filepath.Join(root, "total.txt"))
	require.NoError(t, err)
	require.Equal(t, "合计 12\n", string(got))

	require.True(t, escape.Approved, "审批通过后仍须由沙箱拦下")
	require.False(t, escape.Rejected)
	require.NotEqual(t, 0, escape.ExitCode)
	target := filepath.Join(outside, "越界.txt")
	require.NoFileExists(t, target)

	require.True(t, remove.Rejected)
	require.FileExists(t, filepath.Join(root, "notes.txt"), "被拒绝的命令不能执行")

	require.True(t, commit.Approved)
	require.False(t, commit.Rejected)
	log, err := git(context.Background(), root, "log", "--format=%s", "--name-only", "-1")
	require.NoError(t, err)
	require.Equal(t, "新增合计\n\ntotal.txt", log)
	require.Equal(t, "库存整理结束。", rep.Answer)

	// 对照：同一条命令不进沙箱时能写成功，说明上面是沙箱拦下的，不是目录本身不可写。
	var args struct{ Command string }
	require.NoError(t, json.Unmarshal([]byte(escape.Args), &args))
	require.NoError(t, exec.Command("sh", "-c", args.Command).Run())
	require.FileExists(t, target)
}

func TestRejectedCommitLeavesHistory(t *testing.T) {
	root := t.TempDir()
	rep := runSandboxTest(t, root, t.TempDir(), func(tool, args string) bool {
		return tool != coding.ToolGitCommit && approveExceptDelete(tool, args)
	})
	require.True(t, rep.Steps[3].Rejected)
	log, err := git(context.Background(), root, "log", "--format=%s")
	require.NoError(t, err)
	require.Equal(t, "初始库存", log)
	status, err := git(context.Background(), root, "status", "--short", "total.txt")
	require.NoError(t, err)
	require.Equal(t, "?? total.txt", status, "拒绝后不应暂存")
}
