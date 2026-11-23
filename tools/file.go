package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type FileTool struct {
	Root string
}

func (f *FileTool) Name() string {
	return "file_manager"
}

func (f *FileTool) Description() string {
	return "创建、读取和修改工作目录中的网页文件"
}

func (f *FileTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"action": map[string]interface{}{
				"type": "string",
				"enum": []string{"write", "read"},
			},
			"filename": map[string]interface{}{
				"type": "string",
			},
			"content": map[string]interface{}{
				"type": "string",
			},
		},
		"required": []string{"action", "filename"},
	}
}

func (f *FileTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {

	var input struct {
		Action   string `json:"action"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}

	if err := json.Unmarshal(args, &input); err != nil {
		return "", err
	}

	filename := filepath.Clean(input.Filename)

	if filename == "." ||
		filepath.IsAbs(filename) ||
		filename == ".." ||
		strings.HasPrefix(filename, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("非法文件路径")
	}

	fullPath := filepath.Join(f.Root, filename)

	if input.Action == "write" {
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return "", err
		}

		if err := os.WriteFile(fullPath, []byte(input.Content), 0644); err != nil {
			return "", err
		}

		return "文件创建成功: " + filename, nil
	}

	if input.Action == "read" {
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return "", err
		}

		return string(data), nil
	}

	return "", fmt.Errorf("不支持的操作: %s", input.Action)
}
