# harness-preset：宿主层与项目层的权限合并

依赖 [goagent-harness](https://github.com/kart-io/goagent-harness) `v0.1.0` 的 `preset` 包的离线示例，是本仓库对 harness `preset` 的外部消费方验证（审计 H-10）：`preset` 的导出 API 变化时，这里的编译或测试会先报错。

```bash
go run ./orchestration/harness-preset
go test -race -count=1 ./orchestration/harness-preset
```

两个场景，共用宿主层（可信）定义的 `reader`：只读工作区（`sandbox: read-only`、本地执行器），装配出 `glob`、`grep`、`read_file` 三个读取工具，没有写入与命令。

1. **项目层收紧权限**：仓库内 `.goagent/agents.yml`（不可信）追加一条 `deny grep`。收紧无需授权，`Build` 直接成功。脚本模型先调用 `read_file`（执行），再调用 `grep`（被项目层规则拒绝），最后答复。运行输出列出 `set.Dump()` 的合并结果（每行带来源）、`Manifest.Digest()`、已执行与被拒绝的工具。
2. **项目层扩权**：项目层追加 `allow glob`，这是扩权项。授权前 `Build` 返回 `*preset.TrustRequiredError`，宿主用 `TrustStore.Grant(Root, Digest)` 授权后再装配成功。授权绑定扩权项摘要，规则换成别的工具后需要重新授权；未提供 `TrustStore` 时扩权项一律拒绝。

| 文件 | 内容 |
| --- | --- |
| `main.go` | 宿主层、项目层样例、`assemble`（`FileSources` + `Load` + `Build`）、脚本模型、`builder` 接入 |
| `main_test.go` | 工具集与 deny 生效、清单摘要稳定与随配置变化、授权流程与绑定、无 TrustStore 拒绝 |

## 范围与限制

- 模型是离线脚本（`orchestration/internal/demomodel`），不调用真实模型；通过只说明装配与权限契约成立，不代表模型质量或成本收益。
- 沙箱用只读文件模式加本地执行器，没有命令执行，所以不依赖 Docker、Bubblewrap 或 Landlock；`workspace-write` 的命令隔离、`run_command`、`git_commit` 审批与 linter 不在本示例范围，见 harness 的 `examples/coding-agent`（需要真实模型）。
- 未覆盖 `subagent`、`plan-mode`、`compaction`、`mcp`、`skills` 等其余组件。
- 清单摘要包含工作区路径，不同目录下装配的摘要不同；需要跨机器比对时不能直接用它。
