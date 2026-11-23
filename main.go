package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"web-builder-agent/core"
	"web-builder-agent/mcp"
	"web-builder-agent/skills"
	"web-builder-agent/tools"
)

// loadEnv 读取 .env 文件中的环境变量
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

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// 1. 加载环境变量
	loadEnv()

	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	model := os.Getenv("LLM_MODEL")

	if apiKey == "" || baseURL == "" || model == "" {
		return fmt.Errorf("请检查 .env 文件中的模型配置")
	}

	// 2. 初始化记忆
	memory, err := core.NewMemory("memory/memory.json")
	if err != nil {
		return fmt.Errorf("记忆初始化失败: %w", err)
	}

	// 3. 初始化会话
	session := core.NewSession(core.SystemPrompt)

	// 把长期记忆注入上下文，让模型在重启后仍能接续之前的工作
	if memoryContext := memory.BuildContext(); memoryContext != "" {
		session.AddMessage(core.Message{
			Role:    "system",
			Content: memoryContext,
		})

		fmt.Println("长期记忆已加载。")
	}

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
	`,
	})

	// 4. 初始化工具注册中心
	registry := tools.NewRegistry()

	// 5. 注册原生工具
	fileTool := &tools.FileTool{
		Root: "workspace/generated",
	}

	webTool := &tools.WebTool{
		Files: fileTool,
	}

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

	// 使用独立上下文管理 MCP Server 的生命周期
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

	// 12. 启动命令行交互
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

		// 每次对话设置 180 秒超时
		ctx, cancel := context.WithTimeout(
			context.Background(),
			180*time.Second,
		)

		result, err := agent.Chat(ctx, input)
		cancel()

		if err != nil {
			fmt.Println("Agent 错误:", err)
			continue
		}

		fmt.Println()
		fmt.Println("Agent >", result)
		fmt.Println()
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("输入读取失败: %w", err)
	}

	return nil
}
