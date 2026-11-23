package tools

import (
	"context"
	"encoding/json"
	"fmt"
)

type Tool interface {
	Name() string
	Description() string
	Parameters() map[string]interface{}
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

type Registry struct {
	tools map[string]Tool
}

// NewRegistry 创建新的工具注册器
func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

// Register 注册工具
func (r *Registry) Register(tool Tool) {
	r.tools[tool.Name()] = tool
}

// Get 获取指定名称的工具
func (r *Registry) Get(name string) (Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}

// Execute 执行指定工具并返回结果
func (r *Registry) Execute(
	ctx context.Context,
	name string,
	args json.RawMessage,
) (string, error) {

	tool, ok := r.tools[name]

	if !ok {
		return "", fmt.Errorf("工具不存在: %s", name)
	}

	return tool.Execute(ctx, args)
}

// List 返回所有注册的工具
func (r *Registry) List() []Tool {
	result := make([]Tool, 0, len(r.tools))

	for _, tool := range r.tools {
		result = append(result, tool)
	}

	return result
}
