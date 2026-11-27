package mcp

import (
	"context"
	"fmt"
	"sync"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Manager 负责管理多个 MCP Server。
type Manager struct {
	mu      sync.RWMutex
	clients map[string]*Client
}

// NewManager 创建 MCP 管理器。
func NewManager() *Manager {
	return &Manager{
		clients: make(map[string]*Client),
	}
}

// AddServer 连接 MCP Server 并加入管理器。
func (m *Manager) AddServer(
	ctx context.Context,
	cfg ServerConfig,
) error {
	client, err := Connect(ctx, cfg)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.clients[cfg.Name]; exists {
		_ = client.Close()
		return fmt.Errorf("MCP Server %q 已经存在", cfg.Name)
	}

	m.clients[cfg.Name] = client
	return nil
}

// GetClient 获取指定 MCP Server 的客户端。
// 用于在需要调用 MCP Server 时，根据名称获取对应的客户端。
// 如果客户端不存在，返回 nil 和 false。
func (m *Manager) GetClient(name string) (*Client, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	client, exists := m.clients[name]
	return client, exists
}

// ListAllTools 获取所有 MCP Server 提供的工具。
func (m *Manager) ListAllTools(
	ctx context.Context,
) (map[string][]*sdk.Tool, error) {
	m.mu.RLock()

	clients := make(map[string]*Client, len(m.clients))
	for name, client := range m.clients {
		clients[name] = client
	}

	m.mu.RUnlock()

	result := make(map[string][]*sdk.Tool)

	for name, client := range clients {
		tools, err := client.ListTools(ctx)
		if err != nil {
			return nil, fmt.Errorf(
				"获取 MCP Server %q 的工具失败: %w",
				name,
				err,
			)
		}

		result[name] = tools
	}

	return result, nil
}

// Close 关闭所有 MCP Server 连接。
func (m *Manager) Close() error {
	m.mu.Lock()

	clients := m.clients
	m.clients = make(map[string]*Client)

	m.mu.Unlock()

	var firstErr error

	for name, client := range clients {
		if err := client.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf(
				"关闭 MCP Server %q 失败: %w",
				name,
				err,
			)
		}
	}

	return firstErr
}
