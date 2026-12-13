# 09 - SearXNG Agent 端到端搜索示例

本示例展示如何将 `github.com/kart-io/goagent-contrib/tools/search` 中的 `SearXNGEngine` 注入核心 `tools/search.SearchTool`，并通过 `builder.Build` + `execution.Scope` 组装一个具备实时联网检索能力的 Agent。

## 特性

- **两种 LLM 模式**：
  - 未设置 `OPENAI_API_KEY` 时：默认使用 `testing/mocks.ScriptedClient` 驱动真实的 2 轮工具调用闭环（LLM 发起 `search` 工具调用 -> 请求真实 SearXNG -> 基于返回结果生成汇总回答），无需付费 API Key 即可完整体验端到端流程。
  - 设置 `OPENAI_API_KEY` 时：自动切换为真实 OpenAI LLM（可选 `OPENAI_MODEL`、`OPENAI_BASE_URL`）。
- **可观测性**：通过 `execution.Scope{Observer: ...}` 订阅并打印 `tool.start` / `tool.end` 事件。

## 运行步骤

1. 启动本地 SearXNG（需在 `settings.yml` 的 `search.formats` 中开启 `json`）：

```bash
docker run -d --name searxng -p 127.0.0.1:18080:8080 \
  -v /path/to/settings.yml:/etc/searxng/settings.yml:ro \
  searxng/searxng:latest
```

2. 运行示例（脚本 LLM + 真实 SearXNG）：

```bash
go run ./tools/09-searxng-agent -url http://127.0.0.1:18080 -q "golang context cancel" -n 3
```

3. 使用真实 OpenAI LLM 运行：

```bash
OPENAI_API_KEY=sk-... go run ./tools/09-searxng-agent -url http://127.0.0.1:18080 -q "Go 1.24 有哪些主要变化？"
```

4. 运行端到端测试：

```bash
# 离线单测（httptest 模拟 SearXNG）
go test -race -v ./tools/09-searxng-agent/...

# 连接真实本地 SearXNG 容器
GOAGENT_SEARXNG_URL=http://127.0.0.1:18080 go test -race -v ./tools/09-searxng-agent/...
```
