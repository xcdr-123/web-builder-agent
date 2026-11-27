package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"web-builder-agent/core"
	"web-builder-agent/mcp"
	"web-builder-agent/skills"
	"web-builder-agent/tools"
)

// loadEnv 读取 .env 文件中的环境变量，用于配置模型 API、基础 URL、模型名称等。
func loadEnv() {
	data, err := os.ReadFile(".env")
	if err != nil {
		return
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)

		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
}

// main 主函数 ，负责初始化环境变量、加载记忆、创建会话、添加系统提示、注入长期记忆、注册工具、处理用户输入、生成 HTML、预览网页、保存网页、退出程序
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// 0. 启用终端 ANSI 颜色（重定向到文件时自动降级）
	core.EnableColors()

	// 1. 加载环境变量
	loadEnv()

	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	model := os.Getenv("LLM_MODEL")

	if apiKey == "" || baseURL == "" || model == "" {
		return fmt.Errorf("请检查 .env 文件中的模型配置")
	}

	//  初始化记忆 ，并加载长期记忆文件
	// 用于存储用户与智能体的交互历史，确保在每次请求前可以访问到上一轮的记忆。
	memory, err := core.NewMemory("memory/memory.json")
	if err != nil {
		return fmt.Errorf("记忆初始化失败: %w", err)
	}

	// 3. 初始化会话 ，并添加系统提示 你是一个专业的网页创建助手
	session := core.NewSession(core.SystemPrompt)

	// 长期记忆不再静态注入，由 Context Manager 在每次请求前刷新，
	// 保证本轮写入的记忆在下一轮请求中可见。
	fmt.Println("长期记忆已加载（每轮请求前自动刷新）。")

	// 告诉 Agent 如何使用 Skill。
	session.AddMessage(core.Message{
		Role: "system",
		Content: `
	你拥有 Skill 专业能力加载机制。

	当用户要求创建网页、设计页面或生成 HTML 时：

	1. 先判断当前任务需要哪些专业 Skill。
	2. 如果需要网页视觉设计，调用 skill_load 加载 web-design。
	3. 如果需要 HTML 生成，调用 skill_load 加载 html-generator。
	4. 如果需要响应式设计，调用 skill_load 加载 responsive-design。
	5. 加载完成后，遵循 Skill 中的规范执行任务。
	6. Skill 是专业指导，不是工具。实际文件操作仍然使用 Go 工具或 MCP 工具。
	7. 不要为了简单任务重复加载已经获得的 Skill 内容。
	8. 如果 skill_load 返回了“可用资源”清单，只在确实需要时用 skill_resource 读取对应文件，不要一次加载全部资源。
	`,
	})

	// 4. 初始化工具注册中心
	registry := tools.NewRegistry()

	// 5. 注册原生工具
	fileTool := &tools.FileTool{
		Root: "workspace/generated",
	}
	// 注册网页工具
	webTool := &tools.WebTool{
		Files: fileTool,
	}
	// 注册预览工具
	previewTool := &tools.PreviewTool{
		Directory: "workspace/generated",
		Port:      "8080",
	}

	registry.Register(fileTool)
	registry.Register(webTool)
	registry.Register(previewTool)

	fmt.Println("原生工具注册成功！")

	// 6. 初始化 MCP 管理器
	manager := mcp.NewManager()

	// 使用独立上下文管理 MCP Server 的生命周期 ，确保在程序退出时关闭所有连接
	appCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer func() {
		if err := manager.Close(); err != nil {
			log.Println("关闭 MCP Server 时发生错误:", err)
		}
	}()

	// 7. 加载 MCP Server 配置
	serverConfigs, err := mcp.LoadConfig("mcp/servers.json")
	if err != nil {
		return fmt.Errorf("加载 MCP 配置失败: %w", err)
	}

	// 8. 根据配置连接 MCP Server
	for _, config := range serverConfigs {
		fmt.Println("正在连接 MCP Server:", config.Name)

		if err := manager.AddServer(appCtx, config); err != nil {
			return fmt.Errorf(
				"连接 MCP Server %s 失败: %w",
				config.Name,
				err,
			)
		}

		fmt.Println("MCP Server 连接成功:", config.Name)
	}

	// 9. 将 MCP Server 提供的工具注册到 Agent
	if err := tools.RegisterMCPTools(appCtx, registry, manager); err != nil {
		return fmt.Errorf("注册 MCP 工具失败: %w", err)
	}

	// 初始化 Skill Manager。
	skillManager := skills.NewManager("skill-library")

	// 检查 Skill 文件。
	availableSkills, err := skillManager.List()
	if err != nil {
		return fmt.Errorf("初始化 Skill 失败: %w", err)
	}

	// 注册 Skill Tool。
	registry.Register(&tools.SkillTool{
		Manager: skillManager,
	})
	registry.Register(&tools.SkillResourceTool{
		Manager: skillManager,
	})

	fmt.Printf("Skill 初始化成功，共发现 %d 个 Skill。\n", len(availableSkills))

	fmt.Println("MCP 工具注册成功！")

	// 10. 显示当前所有可用工具
	fmt.Println()
	fmt.Println("========== 当前可用工具 ==========")

	for _, tool := range registry.List() {
		fmt.Printf("- %s: %s\n", tool.Name(), tool.Description())
	}

	fmt.Println("==================================")
	fmt.Println()

	// 11. 初始化 Agent
	agent := core.NewAgent(
		apiKey,
		baseURL,
		model,
		registry,
		session,
		memory,
	)

	// 12. 允许通过环境变量覆盖上下文预算
	if value := os.Getenv("CONTEXT_MAX_TOKENS"); value != "" {
		if tokens, err := strconv.Atoi(value); err == nil && tokens > 0 {
			agent.MaxContextTokens = tokens
		}
	}

	defer func() {
		if !agent.Close(60 * time.Second) {
			fmt.Println("提示: 退出时仍有收尾任务未完成，本次记忆或历史可能未保存")
		}
	}()

	// 13. 启动命令行交互
	fmt.Println("================================")
	fmt.Println("       Go Web Builder Agent")
	fmt.Println("================================")
	fmt.Println("Agent 已启动！输入 exit 退出。")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("You > ")

		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())

		if input == "" {
			continue
		}

		if input == "exit" {
			fmt.Println("Agent 已退出。")
			break
		}

		// 每次对话最多 10 分钟
		ctx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Minute,
		)

		_, err := agent.Chat(ctx, input, func(reply string) {
			fmt.Println()
			fmt.Println("Agent >", reply)
			fmt.Println()
		})
		cancel()

		if err != nil {
			fmt.Println("Agent 错误:", err)
			continue
		}

		// 等收尾流水线完成后再显示下一个提示符，
		// 保证终端顺序是“回复 → 检查/摘要/记忆/历史 → You >”。
		if !agent.WaitCompletion(60 * time.Second) {
			fmt.Println("提示: 收尾流水线未在 60 秒内完成，将在后台继续")
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("输入读取失败: %w", err)
	}

	return nil
}
