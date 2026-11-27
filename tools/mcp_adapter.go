package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	mcpclient "web-builder-agent/mcp"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCPTool 把一个远程 MCP 工具包装成原来的 Tool 接口。
type MCPTool struct {
	client      *mcpclient.Client
	serverName  string
	remoteName  string
	name        string
	description string
	parameters  map[string]interface{}
}

// Name 返回注册到 Agent 的工具名称。
func (t *MCPTool) Name() string {
	return t.name
}

// Description 返回工具描述。
func (t *MCPTool) Description() string {
	return t.description
}

// Parameters 返回 JSON Schema 参数定义。
func (t *MCPTool) Parameters() map[string]interface{} {
	return t.parameters
}

// Execute 通过 MCP Client 执行远程工具。
func (t *MCPTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {
	var arguments map[string]any

	if len(args) == 0 {
		arguments = make(map[string]any)
	} else if err := json.Unmarshal(args, &arguments); err != nil {
		return "", fmt.Errorf("解析 MCP 工具参数失败: %w", err)
	}

	result, err := t.client.CallTool(ctx, t.remoteName, arguments)
	if err != nil {
		return "", err
	}

	output, err := formatMCPResult(result)
	if err != nil {
		return "", err
	}

	if result.IsError {
		return output, fmt.Errorf("MCP 工具执行失败: %s", output)
	}

	return output, nil
}

// RegisterMCPTools 获取所有 MCP 工具，并注册到原来的 Registry。
func RegisterMCPTools(
	ctx context.Context,
	registry *Registry,
	manager *mcpclient.Manager,
) error {
	if registry == nil || manager == nil {
		return fmt.Errorf("Registry 或 MCP Manager 不能为空")
	}

	allTools, err := manager.ListAllTools(ctx)
	if err != nil {
		return err
	}

	for serverName, remoteTools := range allTools {
		client, exists := manager.GetClient(serverName)
		if !exists {
			return fmt.Errorf("找不到 MCP Server 客户端: %s", serverName)
		}

		for _, remote := range remoteTools {
			// 将 MCP InputSchema 转成原 Registry 所需的 map。
			schemaBytes, err := json.Marshal(remote.InputSchema)
			if err != nil {
				return fmt.Errorf("转换工具 %s 的参数结构失败: %w",
					remote.Name, err)
			}

			var parameters map[string]interface{}
			if err := json.Unmarshal(schemaBytes, &parameters); err != nil {
				return fmt.Errorf("解析工具 %s 的参数结构失败: %w",
					remote.Name, err)
			}

			// 给工具名称添加 Server 前缀，避免重名。
			toolName := makeToolName(serverName, remote.Name)

			if _, exists := registry.Get(toolName); exists {
				return fmt.Errorf("工具名称冲突: %s", toolName)
			}

			tool := &MCPTool{
				client:     client,
				serverName: serverName,
				remoteName: remote.Name,
				name:       toolName,
				description: fmt.Sprintf(
					"[MCP Server: %s] %s",
					serverName,
					remote.Description,
				),
				parameters: parameters,
			}

			registry.Register(tool)
		}
	}

	return nil
}

// makeToolName 生成不会与其他 Server 轻易冲突的工具名称。
func makeToolName(serverName, toolName string) string {
	replacer := strings.NewReplacer(
		".", "_",
		"/", "_",
		" ", "_",
		":", "_",
	)

	return "mcp_" + replacer.Replace(serverName) +
		"__" + replacer.Replace(toolName)
}

// formatMCPResult 将 MCP 返回的内容转换成文本。
func formatMCPResult(result *sdk.CallToolResult) (string, error) {
	// 这里通过 JSON 序列化兼容不同 MCP 内容类型。
	data, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("序列化 MCP 返回结果失败: %w", err)
	}

	var value map[string]interface{}
	if err := json.Unmarshal(data, &value); err != nil {
		return "", fmt.Errorf("解析 MCP 返回结果失败: %w", err)
	}

	var output []string

	// 优先提取普通文本内容。
	if contents, ok := value["content"].([]interface{}); ok {
		for _, item := range contents {
			content, ok := item.(map[string]interface{})
			if !ok {
				continue
			}

			if text, ok := content["text"].(string); ok && strings.TrimSpace(text) != "" {
				output = append(output, text)
				continue
			}

			encoded, err := json.Marshal(item)
			if err != nil {
				return "", err
			}
			output = append(output, string(encoded))
		}
	}

	// 没有文本内容时，再退回结构化结果，避免同一份数据重复输出。
	if len(output) == 0 {
		if structured, exists := value["structuredContent"]; exists &&
			structured != nil {
			encoded, err := json.Marshal(structured)
			if err != nil {
				return "", err
			}
			output = append(output, string(encoded))
		}
	}

	if len(output) == 0 {
		return "MCP 工具执行完成，没有返回文本内容", nil
	}

	return strings.Join(output, "\n"), nil
}
