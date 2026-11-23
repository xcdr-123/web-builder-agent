package tools

import (
	"context"
	"encoding/json"
	"fmt"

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

	return fmt.Sprintf(
		"已成功加载 Skill：%s\n\n以下是该 Skill 的专业规范：\n\n%s",
		skill.Name,
		skill.Content,
	), nil
}
