package mcp

import (
	"encoding/json"
	"fmt"
	"os"
)

type ServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type ServersConfig struct {
	Servers []ServerConfig `json:"servers"`
}

// LoadConfig 从指定路径加载 MCP 配置文件
func LoadConfig(path string) ([]ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 MCP 配置失败: %w", err)
	}

	var config ServersConfig

	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析 MCP 配置失败: %w", err)
	}

	return config.Servers, nil
}
