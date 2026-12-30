// Package main 演示使用简化的 Builder API 构建 DeepSeek Agent
//
// 本示例展示：
// - 使用 builder.Spec + builder.Build 声明式构建（无需泛型参数）
// - 用 builder.Spec 组合不同场景的 Agent（简洁、聊天、分析、RAG）
// - ConfigurableAgent 与声明式 builder.Spec
// - 工具集成和中间件配置
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kart-io/goagent/builder"
	"github.com/kart-io/goagent/codec/json"
	"github.com/kart-io/goagent/core/middleware"
	"github.com/kart-io/goagent/interfaces"
	"github.com/kart-io/goagent/llm"
	"github.com/kart-io/goagent/llm/providers"
	"github.com/kart-io/goagent/tools"
)

func main() {
	fmt.Println("========================================")
	fmt.Println("简化 Builder API + DeepSeek 示例")
	fmt.Println("========================================")
	fmt.Println()

	// 从环境变量获取 API Key
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		fmt.Println("警告：未设置 DEEPSEEK_API_KEY 环境变量")
		fmt.Println("提示：export DEEPSEEK_API_KEY=your-api-key")
		fmt.Println("\n使用模拟模式运行示例...")
		runMockExample()
		return
	}

	// 示例 1: builder.Spec 基础用法
	fmt.Println("示例 1: builder.Spec 基础用法")
	fmt.Println("-----------------------------------")
	if err := runSimpleBuilderBasic(apiKey); err != nil {
		fmt.Printf("示例 1 失败: %v\n", err)
	}

	// 示例 2: 最简 Spec 创建
	fmt.Println("\n示例 2: 最简 Spec 创建")
	fmt.Println("-----------------------------------")
	if err := runMinimalSpec(apiKey); err != nil {
		fmt.Printf("示例 2 失败: %v\n", err)
	}

	// 示例 3: builder.Spec + 工具
	fmt.Println("\n示例 3: builder.Spec + 工具")
	fmt.Println("-----------------------------------")
	if err := runSimpleBuilderWithTools(apiKey); err != nil {
		fmt.Printf("示例 3 失败: %v\n", err)
	}

	// 示例 4: 预设配置快速构建
	fmt.Println("\n示例 4: 预设配置快速构建")
	fmt.Println("-----------------------------------")
	if err := runPresetAgents(apiKey); err != nil {
		fmt.Printf("示例 4 失败: %v\n", err)
	}

	// 示例 5: JSON 格式化输出（ResponseFormat）
	fmt.Println("\n示例 5: JSON 格式化输出（ResponseFormat）")
	fmt.Println("-----------------------------------")
	if err := runJSONFormatExample(apiKey); err != nil {
		fmt.Printf("示例 5 失败: %v\n", err)
	}

	fmt.Println("\n所有示例完成!")
}

// runSimpleBuilderBasic 演示 builder.Spec 基础用法
func runSimpleBuilderBasic(apiKey string) error {
	// 创建 DeepSeek LLM 客户端
	fmt.Println("创建 DeepSeek LLM 客户端...")
	llmClient, err := providers.NewDeepSeekWithOptions(
		llm.WithAPIKey(apiKey),
		llm.WithModel("deepseek-chat"),
		llm.WithTemperature(0.7),
		llm.WithMaxTokens(2000),
		llm.WithTimeout(60*time.Second),
	)
	if err != nil {
		return fmt.Errorf("创建 DeepSeek 客户端失败: %w", err)
	}

	// 使用 builder.Spec - 无需泛型参数
	fmt.Println("使用 builder.Spec 构建 Agent...")
	agent, err := builder.Build(context.Background(), builder.Spec{Client: llmClient, SystemPrompt: "你是一个友好的 AI 助手，擅长用简洁明了的语言回答问题。", Loop: builder.LoopConfig{MaxIterations: 10, Timeout: 5 * time.Minute}})
	if err != nil {
		return fmt.Errorf("构建 Agent 失败: %w", err)
	}

	// 运行 Agent
	fmt.Println("运行 Agent...")
	ctx := context.Background()
	input := "请用一句话介绍 Go 语言的主要特点"

	output, err := agent.AsRunnable().Invoke(ctx, input)
	if err != nil {
		return fmt.Errorf("agent 执行失败: %w", err)
	}

	// 显示结果
	fmt.Println("\n结果:")
	fmt.Printf("回复: %v\n", output.Result)
	if output.Duration > 0 {
		fmt.Printf("耗时: %v\n", output.Duration)
	}
	// 显示 Token 使用统计
	if output.TokenUsage != nil {
		fmt.Println("\nToken 使用统计:")
		fmt.Printf("  输入 Tokens: %d\n", output.TokenUsage.PromptTokens)
		fmt.Printf("  输出 Tokens: %d\n", output.TokenUsage.CompletionTokens)
		fmt.Printf("  总计 Tokens: %d\n", output.TokenUsage.TotalTokens)
	}

	return nil
}

// runMinimalSpec 演示最简 Spec 创建 Agent
func runMinimalSpec(apiKey string) error {
	// 创建 DeepSeek LLM 客户端
	llmClient, err := providers.NewDeepSeekWithOptions(
		llm.WithAPIKey(apiKey),
		llm.WithModel("deepseek-chat"),
		llm.WithTemperature(0.7),
		llm.WithTimeout(60*time.Second),
		llm.WithMaxTokens(2000),
	)
	if err != nil {
		return fmt.Errorf("创建 DeepSeek 客户端失败: %w", err)
	}

	// 只设置 Client、系统提示和循环限额
	fmt.Println("使用最简 Spec 创建...")
	ctx := context.Background()
	agent, err := builder.Build(ctx, builder.Spec{
		Client:       llmClient,
		SystemPrompt: "你是一个专业的技术顾问。",
		Loop:         presetLoop(),
	})
	if err != nil {
		return fmt.Errorf("创建 Agent 失败: %w", err)
	}

	// 运行 Agent
	output, err := agent.AsRunnable().Invoke(ctx, "什么是微服务架构？请简要说明。")
	if err != nil {
		return fmt.Errorf("agent 执行失败: %w", err)
	}

	fmt.Println("\n结果:")
	fmt.Printf("回复: %v\n", output.Result)
	// 显示 Token 使用统计
	if output.TokenUsage != nil {
		fmt.Println("\nToken 使用统计:")
		fmt.Printf("  输入 Tokens: %d\n", output.TokenUsage.PromptTokens)
		fmt.Printf("  输出 Tokens: %d\n", output.TokenUsage.CompletionTokens)
		fmt.Printf("  总计 Tokens: %d\n", output.TokenUsage.TotalTokens)
	}
	return nil
}

// runSimpleBuilderWithTools 演示 builder.Spec + 工具
func runSimpleBuilderWithTools(apiKey string) error {
	// 创建 DeepSeek LLM 客户端
	llmClient, err := providers.NewDeepSeekWithOptions(
		llm.WithAPIKey(apiKey),
		llm.WithModel("deepseek-chat"),
		llm.WithTemperature(0.7),
		llm.WithMaxTokens(2000),
		llm.WithTimeout(60*time.Second),
	)
	if err != nil {
		return fmt.Errorf("创建 DeepSeek 客户端失败: %w", err)
	}

	// 创建工具
	fmt.Println("创建工具...")
	calculatorTool := createCalculatorTool()
	timeTool := createTimeTool()

	// 使用 builder.Spec 构建带工具的 Agent
	fmt.Println("构建带工具的 Agent...")
	agent, err := builder.Build(context.Background(), builder.Spec{Client: llmClient, SystemPrompt: "你是一个智能助手，可以使用工具来帮助用户完成任务。", Tools: []interfaces.Tool{calculatorTool, timeTool}, ToolOverrides: map[string]tools.MetadataOverride{"calculator": {Danger: interfaces.DangerLow, ReadOnly: true}, "get_current_time": {Danger: interfaces.DangerLow, ReadOnly: true}}, Loop: builder.LoopConfig{MaxIterations: 10, Timeout: 30 * time.Second}})
	if err != nil {
		return fmt.Errorf("构建 Agent 失败: %w", err)
	}

	// 运行任务
	fmt.Println("运行任务...")
	ctx := context.Background()
	input := "请帮我计算 25 * 4，然后告诉我现在的时间"

	output, err := agent.AsRunnable().Invoke(ctx, input)
	if err != nil {
		return fmt.Errorf("agent 执行失败: %w", err)
	}

	fmt.Println("\n结果:")
	fmt.Printf("回复: %v\n", output.Result)
	fmt.Printf("耗时: %v\n", output.Duration)
	// 显示 Token 使用统计
	if output.TokenUsage != nil {
		fmt.Println("\nToken 使用统计:")
		fmt.Printf("  输入 Tokens: %d\n", output.TokenUsage.PromptTokens)
		fmt.Printf("  输出 Tokens: %d\n", output.TokenUsage.CompletionTokens)
		fmt.Printf("  总计 Tokens: %d\n", output.TokenUsage.TotalTokens)
	}

	return nil
}

// presetLoop 返回示例共用的循环限额
func presetLoop() builder.LoopConfig {
	return builder.LoopConfig{
		MaxIterations: 10,
		Timeout:       5 * time.Minute,
	}
}

// runPresetAgents 演示不同场景的 Spec 组合
func runPresetAgents(apiKey string) error {
	// 创建 DeepSeek LLM 客户端
	llmClient, err := providers.NewDeepSeekWithOptions(
		llm.WithAPIKey(apiKey),
		llm.WithModel("deepseek-chat"),
		llm.WithTemperature(0.7),
		llm.WithTimeout(60*time.Second),
		llm.WithMaxTokens(2000),
	)
	if err != nil {
		return fmt.Errorf("创建 DeepSeek 客户端失败: %w", err)
	}

	// 累计 Token 使用统计
	var totalPromptTokens, totalCompletionTokens, totalTokens int

	ctx := context.Background()

	// 1. 聊天机器人：较高温度
	fmt.Println("1. 创建聊天机器人 Agent...")
	chatAgent, err := builder.Build(ctx, builder.Spec{
		Client:       llmClient,
		SystemPrompt: "You are a helpful assistant chatting with 用户.",
		Model:        builder.ModelConfig{Temperature: 0.8, TemperatureSet: true},
		Loop:         presetLoop(),
		Metadata:     map[string]any{"type": "chatbot", "user_name": "用户"},
	})
	if err != nil {
		return fmt.Errorf("创建聊天机器人 Agent 失败: %w", err)
	}

	output, err := chatAgent.AsRunnable().Invoke(ctx, "你好！")
	if err != nil {
		return fmt.Errorf("聊天机器人 Agent 执行失败: %w", err)
	}
	fmt.Printf("聊天机器人回复: %v\n", output.Result)
	if output.TokenUsage != nil {
		totalPromptTokens += output.TokenUsage.PromptTokens
		totalCompletionTokens += output.TokenUsage.CompletionTokens
		totalTokens += output.TokenUsage.TotalTokens
	}

	// 2. 数据分析：低温度、更多迭代，并记录耗时
	fmt.Println("\n2. 创建数据分析 Agent...")
	analysisLoop := presetLoop()
	analysisLoop.MaxIterations = 20
	analysisAgent, err := builder.Build(ctx, builder.Spec{
		Client:       llmClient,
		SystemPrompt: "You are a data analysis expert. Analyze data thoroughly and provide structured, accurate insights.",
		Model:        builder.ModelConfig{Temperature: 0.1, TemperatureSet: true},
		Loop:         analysisLoop,
		Middleware:   []middleware.Middleware{middleware.NewTimingMiddleware()},
		Metadata:     map[string]any{"type": "analysis"},
	})
	if err != nil {
		return fmt.Errorf("创建数据分析 Agent 失败: %w", err)
	}

	output, err = analysisAgent.AsRunnable().Invoke(ctx, "分析一下：数字 1,2,3,4,5 的平均值和总和是多少？")
	if err != nil {
		return fmt.Errorf("数据分析 Agent 执行失败: %w", err)
	}
	fmt.Printf("数据分析回复: %v\n", output.Result)
	if output.TokenUsage != nil {
		totalPromptTokens += output.TokenUsage.PromptTokens
		totalCompletionTokens += output.TokenUsage.CompletionTokens
		totalTokens += output.TokenUsage.TotalTokens
	}

	// 3. RAG：低温度、限制输出长度；未设 Retriever，仅演示提示词与参数
	fmt.Println("\n3. 创建 RAG Agent...")
	ragAgent, err := builder.Build(ctx, builder.Spec{
		Client:       llmClient,
		SystemPrompt: "You are a helpful assistant. Answer questions based on the provided context.",
		Model:        builder.ModelConfig{MaxTokens: 3000, Temperature: 0.3, TemperatureSet: true},
		Loop:         presetLoop(),
		Middleware:   []middleware.Middleware{middleware.NewTimingMiddleware()},
		Metadata:     map[string]any{"type": "rag"},
	})
	if err != nil {
		return fmt.Errorf("创建 RAG Agent 失败: %w", err)
	}

	output, err = ragAgent.AsRunnable().Invoke(ctx, "请总结一下 Go 语言的并发特性。")
	if err != nil {
		return fmt.Errorf("RAG Agent 执行失败: %w", err)
	}
	fmt.Printf("RAG 回复: %v\n", output.Result)
	if output.TokenUsage != nil {
		totalPromptTokens += output.TokenUsage.PromptTokens
		totalCompletionTokens += output.TokenUsage.CompletionTokens
		totalTokens += output.TokenUsage.TotalTokens
	}

	// 显示累计 Token 使用统计
	fmt.Println("\n累计 Token 使用统计:")
	fmt.Printf("  输入 Tokens: %d\n", totalPromptTokens)
	fmt.Printf("  输出 Tokens: %d\n", totalCompletionTokens)
	fmt.Printf("  总计 Tokens: %d\n", totalTokens)

	return nil
}

// createCalculatorTool 创建计算器工具
func createCalculatorTool() interfaces.Tool {
	tool, err := tools.NewFunctionToolBuilder("calculator").
		WithDescription("执行数学计算，支持基本的加减乘除运算。输入格式：'15 * 8'").
		WithArgsSchema(`{
			"type": "object",
			"properties": {
				"expression": {
					"type": "string",
					"description": "要计算的数学表达式，如 '15 * 8'"
				}
			},
			"required": ["expression"]
		}`).
		WithFunction(func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			expression, ok := args["expression"].(string)
			if !ok {
				return nil, fmt.Errorf("需要提供 expression 参数")
			}

			// 简化的计算器实现
			parts := strings.Fields(expression)
			if len(parts) == 3 {
				var num1, num2 float64
				var op string
				if _, err := fmt.Sscanf(parts[0], "%f", &num1); err != nil {
					return nil, fmt.Errorf("无效的第一个数字: %w", err)
				}
				op = parts[1]
				if _, err := fmt.Sscanf(parts[2], "%f", &num2); err != nil {
					return nil, fmt.Errorf("无效的第二个数字: %w", err)
				}

				var result float64
				switch op {
				case "+":
					result = num1 + num2
				case "-":
					result = num1 - num2
				case "*":
					result = num1 * num2
				case "/":
					if num2 == 0 {
						return nil, fmt.Errorf("除数不能为零")
					}
					result = num1 / num2
				default:
					return nil, fmt.Errorf("不支持的运算符: %s", op)
				}

				return map[string]interface{}{
					"expression": expression,
					"result":     result,
				}, nil
			}

			return nil, fmt.Errorf("无效的表达式格式")
		}).
		Build()
	if err != nil {
		panic(fmt.Sprintf("创建计算器工具失败: %v", err))
	}
	return tool
}

// createTimeTool 创建时间查询工具
func createTimeTool() interfaces.Tool {
	tool, err := tools.NewFunctionToolBuilder("get_current_time").
		WithDescription("获取当前时间").
		WithArgsSchema(`{
			"type": "object",
			"properties": {
				"timezone": {
					"type": "string",
					"description": "时区，如 'Asia/Shanghai', 'UTC'",
					"default": "Asia/Shanghai"
				}
			}
		}`).
		WithFunction(func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			timezone := "Asia/Shanghai"
			if tz, ok := args["timezone"].(string); ok && tz != "" {
				timezone = tz
			}

			loc, err := time.LoadLocation(timezone)
			if err != nil {
				loc = time.UTC
				timezone = "UTC"
			}

			now := time.Now().In(loc)

			return map[string]interface{}{
				"time":      now.Format("2006-01-02 15:04:05"),
				"timezone":  timezone,
				"timestamp": now.Unix(),
				"weekday":   now.Weekday().String(),
			}, nil
		}).
		Build()
	if err != nil {
		panic(fmt.Sprintf("创建时间工具失败: %v", err))
	}
	return tool
}

// runMockExample 在没有 API Key 时运行的模拟示例
func runMockExample() {
	fmt.Println("模拟模式示例")
	fmt.Println("-----------------------------------")
	fmt.Println("\n简化 Builder API 使用方法：")
	fmt.Println()
	fmt.Println("1. builder.Build + builder.Spec - 基础用法（推荐）:")
	fmt.Print(`
   // 声明式配置，无需泛型参数
   agent, err := builder.Build(context.Background(), builder.Spec{
       Client:       llmClient,
       SystemPrompt: "你是一个友好的 AI 助手",
       Loop: builder.LoopConfig{
           MaxIterations: 10,
           Timeout:       5 * time.Minute,
       },
   })
`)
	fmt.Println("2. 最简 Spec:")
	fmt.Print(`
   // 只设置 Client、系统提示和循环限额
   agent, err := builder.Build(ctx, builder.Spec{
       Client:       llmClient,
       SystemPrompt: "你是一个技术顾问",
       Loop:         builder.LoopConfig{MaxIterations: 10, Timeout: 5 * time.Minute},
   })
`)
	fmt.Println("3. 不同场景的 Spec:")
	fmt.Print(`
   // 聊天机器人：Temperature 0.8，需同时设 TemperatureSet
   chatAgent, _ := builder.Build(ctx, builder.Spec{
       Client:       llmClient,
       SystemPrompt: "你是一个友好的助手",
       Model:        builder.ModelConfig{Temperature: 0.8, TemperatureSet: true},
   })

   // 数据分析：Temperature 0.1，Loop.MaxIterations 20
   analysisAgent, _ := builder.Build(ctx, builder.Spec{
       Client: llmClient,
       Model:  builder.ModelConfig{Temperature: 0.1, TemperatureSet: true},
       Loop:   builder.LoopConfig{MaxIterations: 20},
   })

   // RAG：Spec.Retriever 与 Spec.Retrieval
   ragAgent, _ := builder.Build(ctx, builder.Spec{
       Client:    llmClient,
       Retriever: retriever,
       Retrieval: builder.RetrievalConfig{MaxDocuments: 4, MaxContextRunes: 12000},
   })
`)
	fmt.Println("4. 声明式 Spec 说明:")
	fmt.Print(`
   // 使用 builder.Spec 描述完整配置，交由 builder.Build 一次性校验并构建
   spec := builder.Spec{
       Client:       client,
       SystemPrompt: "...",
       Loop:         builder.LoopConfig{MaxIterations: 10, Timeout: 5 * time.Minute},
   }
   agent, err := builder.Build(context.Background(), spec)
`)
	fmt.Println()
	fmt.Println("配置步骤:")
	fmt.Println("   1. 访问 https://platform.deepseek.com/ 获取 API Key")
	fmt.Println("   2. 设置环境变量: export DEEPSEEK_API_KEY=your-key")
	fmt.Println("   3. 运行此程序: go run main.go")
}

// runJSONFormatExample 演示 JSON 格式化输出（ResponseFormat）
func runJSONFormatExample(apiKey string) error {
	// 创建支持 JSON 格式输出的 DeepSeek LLM 客户端
	fmt.Println("创建支持 JSON 格式输出的 DeepSeek 客户端...")
	llmClient, err := providers.NewDeepSeekWithOptions(
		llm.WithAPIKey(apiKey),
		llm.WithModel("deepseek-chat"),
		llm.WithTemperature(0.3), // 较低温度确保 JSON 格式稳定
		llm.WithMaxTokens(1000),
		llm.WithJSONResponse(), // 启用 JSON 格式输出
		llm.WithTimeout(60*time.Second),
	)
	if err != nil {
		return fmt.Errorf("创建 DeepSeek 客户端失败: %w", err)
	}

	// 使用 builder.Spec 构建 Agent
	fmt.Println("构建支持 JSON 输出的 Agent...")
	agent, err := builder.Build(context.Background(), builder.Spec{Client: llmClient, SystemPrompt: `你是一个数据分析助手，必须以 JSON 格式回复。
请严格按照以下格式输出：
{
  "analysis": "分析内容",
  "result": "结果",
  "confidence": 0.0-1.0之间的数字
}`, Loop: builder.LoopConfig{MaxIterations: 10, Timeout: 5 * time.Minute}})
	if err != nil {
		return fmt.Errorf("构建 Agent 失败: %w", err)
	}

	// 运行 Agent
	fmt.Println("请求 JSON 格式响应...")
	ctx := context.Background()
	input := "分析数字序列 2, 4, 6, 8, 10 的规律"

	output, err := agent.AsRunnable().Invoke(ctx, input)
	if err != nil {
		return fmt.Errorf("agent 执行失败: %w", err)
	}

	// 显示 JSON 格式结果
	fmt.Println("\n结果（JSON 格式）:")
	fmt.Printf("%v\n", output.Result)

	// 尝试解析 JSON 验证格式
	var jsonResult map[string]interface{}
	resultStr, ok := output.Result.(string)
	if ok {
		if err := json.Unmarshal([]byte(resultStr), &jsonResult); err == nil {
			fmt.Println("\n解析后的 JSON 字段:")
			for key, value := range jsonResult {
				fmt.Printf("  %s: %v\n", key, value)
			}
		}
	}

	// 显示 Token 使用统计
	if output.TokenUsage != nil {
		fmt.Println("\nToken 使用统计:")
		fmt.Printf("  输入 Tokens: %d\n", output.TokenUsage.PromptTokens)
		fmt.Printf("  输出 Tokens: %d\n", output.TokenUsage.CompletionTokens)
		fmt.Printf("  总计 Tokens: %d\n", output.TokenUsage.TotalTokens)
	}

	return nil
}
