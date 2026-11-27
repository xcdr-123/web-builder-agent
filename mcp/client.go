package mcp

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Client 表示与一个 MCP Server 的连接。
type Client struct {
	name    string
	session *sdk.ClientSession
}

// Connect 启动 MCP Server，并建立连接。
func Connect(ctx context.Context, cfg ServerConfig) (*Client, error) {
	if cfg.Name == "" {
		return nil, fmt.Errorf("MCP Server 名称不能为空")
	}
	if cfg.Command == "" {
		return nil, fmt.Errorf("MCP Server 启动命令不能为空")
	}

	// 创建 MCP 客户端。
	mcpClient := sdk.NewClient(
		&sdk.Implementation{
			Name:    "web-builder-agent",
			Version: "1.0.0",
		},
		nil,
	)

	// 创建需要启动的外部进程。
	cmd := exec.Command(cfg.Command, cfg.Args...)

	// 继承当前环境变量，并追加 MCP Server 自己的环境变量。
	cmd.Env = os.Environ()
	for key, value := range cfg.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}

	// MCP Server 通过 stdio 传递 JSON-RPC，stderr 是它自己的日志通道。
	// 直接丢弃能避免 Server 的调试输出污染主 Agent 的终端，
	// 也防止 PowerShell 5 把 stderr 任何输出当成错误。
	// 如果以后需要排查 Server 崩溃，可以改成重定向到单独的日志文件。
	cmd.Stderr = nil

	// 使用 stdio 传输方式建立连接。
	transport := &sdk.CommandTransport{
		Command: cmd,
	}

	session, err := mcpClient.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf(
			"连接 MCP Server %q 失败: %w",
			cfg.Name,
			err,
		)
	}

	return &Client{
		name:    cfg.Name,
		session: session,
	}, nil
}

// ListTools 获取 MCP Server 提供的工具。
func (c *Client) ListTools(ctx context.Context) ([]*sdk.Tool, error) {
	if c == nil || c.session == nil {
		return nil, fmt.Errorf("MCP 客户端尚未连接")
	}

	result, err := c.session.ListTools(
		ctx,
		&sdk.ListToolsParams{},
	)
	if err != nil {
		return nil, fmt.Errorf("获取 MCP 工具列表失败: %w", err)
	}

	return result.Tools, nil
}

// CallTool 调用 MCP Server 中指定的工具。
func (c *Client) CallTool(
	ctx context.Context,
	name string,
	args map[string]any,
) (*sdk.CallToolResult, error) {
	if c == nil || c.session == nil {
		return nil, fmt.Errorf("MCP 客户端尚未连接")
	}

	result, err := c.session.CallTool(
		ctx,
		&sdk.CallToolParams{
			Name:      name,
			Arguments: args,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("调用 MCP 工具 %q 失败: %w", name, err)
	}

	return result, nil
}

// Close 关闭 MCP 连接。
func (c *Client) Close() error {
	if c == nil || c.session == nil {
		return nil
	}

	return c.session.Close()
}
