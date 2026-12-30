# harness-planning：计划确认门与证据引用

依赖 [goagent-harness](https://github.com/kart-io/goagent-harness) `v0.1.1` 的 `planning` 包的离线示例，是本仓库对 harness 的外部消费方验证（审计 H-10）：harness 的导出 API 变化时，这里的编译或测试会先报错。

场景：宿主冻结两份站点材料（north=5、south=7），规划器给出两个提取任务和一个汇总任务。`Config.ConfirmPlan` 开启，计划在执行前等待宿主确认；批准绑定目标摘要、计划修订号与计划摘要。

```bash
dir="$(mktemp -d)"
go run ./orchestration/harness-planning -state-dir "$dir"      # 打印 status: waiting；interrupts[0].key 是中断键，id 为 plan/confirm/1，info.plan_digest 是计划摘要
go run ./orchestration/harness-planning -state-dir "$dir" \
  -resume-key <interrupts[0].key> -answer '{"plan_digest":"<info.plan_digest>","approved":true}'
```

批准后两个提取任务并行执行，汇总任务引用已验收的提取产物，报告总数为 12。回答 `{"plan_digest":…,"approved":false,"reason":"…"}` 则不执行任何任务；摘要与当前计划不符的回答被拒绝。

| 文件 | 内容 |
| --- | --- |
| `scenario.go` | 冻结的目标与来源、脚本化的规划器/执行器/审查器 |
| `main.go` | 文件存储、持久根预算、`execution.Scope`，以及 Run/Resume |
| `main_test.go` | 批准路径（含重启后续接）、拒绝路径、摘要不符 |

## 范围与限制

- 全部组件为离线脚本，不调用模型；通过只说明控制契约成立，不代表模型质量或成本收益。
- 只覆盖 `planning`；`preset` 的消费方验证见 [harness-preset](../harness-preset/README.md)。
- 返工（`Member.Reworkable`）与宿主修订稿未演示，见 harness 的 `planning/README.md`。
