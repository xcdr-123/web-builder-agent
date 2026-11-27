package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"web-builder-agent/skills"
)

// SkillTool 将 Skill 能力接入 Agent。
type SkillTool struct {
	Manager *skills.Manager
}

// Name 工具名称
func (t *SkillTool) Name() string {
	return "skill_load"
}

// Description 描述 Skill 工具的功能。
func (t *SkillTool) Description() string {
	available, err := t.Manager.Describe()
	if err != nil {
		available = "暂时无法读取 Skill 列表"
	}

	return "加载指定的专业 Skill，获取完整的工作规范和执行流程。" +
		"当任务需要专业网页设计、HTML 生成或响应式设计时，" +
		"先使用此工具加载对应 Skill。" +
		"加载结果会附带可用资源清单，资源需再用 skill_resource 按需读取。" +
		"\n当前可用 Skill：\n" + available
}

// Parameters 工具参数
func (t *SkillTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type":        "string",
				"description": "要加载的 Skill 名称，例如 web-design",
			},
		},
		"required": []string{"name"},
	}
}

// Execute 执行 Skill 工具
func (t *SkillTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	var params struct {
		Name string `json:"name"`
	}

	if err := json.Unmarshal(args, &params); err != nil {
		return "", fmt.Errorf("解析 Skill 参数失败: %w", err)
	}

	if params.Name == "" {
		return "", fmt.Errorf("Skill 名称不能为空")
	}

	skill, err := t.Manager.Get(params.Name)
	if err != nil {
		return "", err
	}

	result := fmt.Sprintf(
		"已成功加载 Skill：%s\n\n以下是该 Skill 的专业规范：\n\n%s",
		skill.Name,
		skill.Content,
	)

	if len(skill.Resources) == 0 {
		return result, nil
	}

	var builder strings.Builder
	builder.WriteString(result)
	builder.WriteString(
		"\n\n可用资源（需要时用 skill_resource 读取，不要一次全部加载）：",
	)

	for _, resource := range skill.Resources {
		fmt.Fprintf(
			&builder,
			"\n- %s (%s)",
			resource.Path,
			formatBytes(resource.Size),
		)
	}

	return builder.String(), nil
}

func formatBytes(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
}

// SkillResourceTool 按需读取 Skill 目录下的附加资源。
type SkillResourceTool struct {
	Manager *skills.Manager
}

// Name 工具名称
func (t *SkillResourceTool) Name() string {
	return "skill_resource"
}

// Description 描述资源读取工具的功能。
func (t *SkillResourceTool) Description() string {
	return "读取指定 Skill 目录下的附加资源文件（参考资料、模板、示例等）。" +
		"只能读取 skill_load 返回的“可用资源”清单中的路径；" +
		"按需读取，不要一次加载全部资源。"
}

// Parameters 工具参数
func (t *SkillResourceTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"type":        "string",
				"description": "Skill 名称，例如 web-design",
			},
			"path": map[string]interface{}{
				"type":        "string",
				"description": "资源相对路径，必须来自 skill_load 返回的可用资源清单",
			},
		},
		"required": []string{"name", "path"},
	}
}

// Execute 读取指定资源
func (t *SkillResourceTool) Execute(
	ctx context.Context,
	args json.RawMessage,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	var params struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}

	if err := json.Unmarshal(args, &params); err != nil {
		return "", fmt.Errorf("解析资源参数失败: %w", err)
	}

	if strings.TrimSpace(params.Name) == "" {
		return "", fmt.Errorf("Skill 名称不能为空")
	}
	if strings.TrimSpace(params.Path) == "" {
		return "", fmt.Errorf("资源路径不能为空")
	}

	content, err := t.Manager.ReadResource(params.Name, params.Path)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"Skill：%s\n资源：%s\n\n%s",
		params.Name,
		params.Path,
		content,
	), nil
}
