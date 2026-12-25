package main

import (
	"errors"
	"testing"

	p "github.com/kart-io/goagent-harness/planning"
	"github.com/kart-io/goagent/codec/json"
	"github.com/kart-io/goagent/core/durable"
	"github.com/kart-io/goagent/workflow"
	"github.com/stretchr/testify/require"
)

// waitForConfirm 跑到计划确认门并返回等待点与计划摘要；确认前不得分配任何任务。
func waitForConfirm(t *testing.T, dir string) (key, digest string) {
	t.Helper()
	snap, err := run(t.Context(), dir, "", nil)
	require.ErrorIs(t, err, durable.ErrApprovalRequired)
	require.True(t, snap.Waiting)
	require.Len(t, snap.Interrupts, 1)
	require.Empty(t, snap.State.Attempts, "确认前不能分配任何任务")
	var info struct {
		Digest string `json:"plan_digest"`
	}
	require.NoError(t, json.Unmarshal(snap.Interrupts[0].Info, &info))
	require.NotEmpty(t, info.Digest)
	return snap.Interrupts[0].Key, info.Digest
}

func answer(t *testing.T, dir, key string, v any) (*workflow.GraphSnapshot[p.State], error) {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return run(t.Context(), dir, key, raw)
}

func TestApprovedPlanRunsAndReportsCitedTotal(t *testing.T) {
	dir := t.TempDir()
	key, digest := waitForConfirm(t, dir)
	// 回答由新的进程内实例完成：状态全部来自文件存储，等价于重启后续接。
	snap, err := answer(t, dir, key, map[string]any{"plan_digest": digest, "approved": true})
	require.NoError(t, err)
	require.True(t, snap.Done)
	require.Equal(t, "succeeded", snap.State.Outcome.Status, snap.State.Outcome.Reason)
	require.Equal(t, digest, snap.State.PlanApproval.PlanDigest)
	var report p.Artifact
	for _, a := range snap.State.Accepted {
		if a.Name == "report" {
			report = a
		}
	}
	require.JSONEq(t, `{"total":12}`, string(report.Content))
	require.Len(t, report.Sources, 2)
	for _, ref := range report.Sources {
		require.NoError(t, p.ValidateEvidence(ref, nil, snap.State.Accepted))
	}
}

func TestRejectedPlanDoesNotExecute(t *testing.T) {
	dir := t.TempDir()
	key, digest := waitForConfirm(t, dir)
	snap, err := answer(t, dir, key, map[string]any{"plan_digest": digest, "approved": false, "reason": "范围不对"})
	if err != nil {
		require.False(t, errors.Is(err, durable.ErrApprovalRequired), "拒绝后不应再次等待同一版计划")
	}
	require.NotNil(t, snap)
	require.NotEqual(t, "succeeded", snap.State.Outcome.Status)
	require.Empty(t, snap.State.Accepted, "被拒绝的计划不得产出任何已验收产物")
}

func TestMismatchedDigestIsNotApproval(t *testing.T) {
	dir := t.TempDir()
	key, _ := waitForConfirm(t, dir)
	_, err := answer(t, dir, key, map[string]any{"plan_digest": "其它计划", "approved": true})
	require.Error(t, err)
}
