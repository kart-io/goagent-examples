# DeepSeek + Builder Spec 示例

用 `builder.Build`（`builder.Spec`）与 DeepSeek（`deepseek-chat`）构建 Agent，演示工具、用量钩子、常用配置和聊天温度设置。

## 运行

```bash
export DEEPSEEK_API_KEY=your-api-key
go run ./examples/basic/11-deepseek-with-builder
```

未设置 `DEEPSEEK_API_KEY` 时进入模拟模式：只打印功能说明和一段示例代码，不发起请求。

## 内容

| 示例 | 函数 | 要点 |
| --- | --- | --- |
| 1 基础 | `runBasicAgentBuilder` | `Spec.SystemPrompt`，`AsRunnable().Invoke` |
| 2 工具 | `runAgentBuilderWithTools` | `Spec.Tools`（calculator、weather、time）、`Identity.Verbose: true`、`Loop{MaxIterations: 10, Timeout: 30s}`，`AsRunnable().Invoke(ctx, "请帮我计算 15 * 8，然后告诉我现在的时间")` |
| 3 用量 | `runAgentBuilderWithMiddleware` | `Identity.UsageHook` 累计 `budget.UsageEvent` 中的 token，结束后按 $0.21/M tokens 估算成本 |
| 4 配置 | `runAgentBuilderWithConfig` | 通过 `Spec.Metadata` 与 `Loop`、`Model` 分组配置 `MaxIterations`、`Timeout`、`MaxTokens`、`Temperature` 等 |
| 5 聊天配置 | `runChatbotAgent` | `Model{Temperature: 0.8, TemperatureSet: true}` 设置聊天温度后进行三轮对话 |

工具均由 `tools.NewFunctionToolBuilder` 创建：`calculator` 解析以空格分隔的 `a op b` 四则运算，`get_weather` 返回模拟数据，`get_current_time` 返回当前时间。

```go
agent, err := builder.Build(ctx, builder.Spec{
    Client:       llmClient,
    SystemPrompt: "你是一个智能助手，可以使用工具来帮助用户完成任务。",
    Tools:        []interfaces.Tool{calculatorTool, weatherTool, timeTool},
    // 直接传入的工具须由宿主确认只读，否则 Build 报错
    ToolOverrides: map[string]tools.MetadataOverride{
        "calculator":       {Danger: interfaces.DangerLow, ReadOnly: true},
        "get_weather":      {Danger: interfaces.DangerLow, ReadOnly: true},
        "get_current_time": {Danger: interfaces.DangerLow, ReadOnly: true},
    },
    Loop: builder.LoopConfig{
        MaxIterations: 10,
        Timeout:       30 * time.Second,
    },
})
output, err := agent.AsRunnable().Invoke(ctx, input)
```

RAG 与数据分析场景同样用显式 `builder.Spec` 表达：检索用 `Spec.Retriever` 与 `Spec.Retrieval`，分析场景降低 `Model.Temperature` 并提高 `Loop.MaxIterations`，见 [13-simple-builder-deepseek](../13-simple-builder-deepseek/main.go)。
