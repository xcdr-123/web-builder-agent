package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Load 从指定目录加载 Skill。
func Load(root, name string) (*Skill, error) {
	if name == "" || filepath.Base(name) != name ||
		name == "." || name == ".." {
		return nil, fmt.Errorf("无效的 Skill 名称: %s", name)
	}

	rootPath, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	skillPath := filepath.Join(rootPath, name, "SKILL.md")

	// 防止通过路径穿越读取目录外的文件。
	rel, err := filepath.Rel(rootPath, skillPath)
	if err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("Skill 路径超出允许目录")
	}

	data, err := os.ReadFile(skillPath)
	if err != nil {
		return nil, fmt.Errorf("读取 Skill 失败: %w", err)
	}

	content := strings.TrimSpace(string(data))
	if content == "" {
		return nil, fmt.Errorf("Skill 内容不能为空: %s", name)
	}

	skill := &Skill{
		Name:    name,
		Path:    skillPath,
		Content: content,
	}

	skill.Description = parseDescription(content)

	if skill.Description == "" {
		skill.Description = "专业能力: " + name
	}

	return skill, nil
}

// parseDescription 简单读取 YAML Front Matter 中的 description。
func parseDescription(content string) string {
	lines := strings.Split(content, "\n")

	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}

	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)

		if line == "---" {
			break
		}

		key, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(key) == "description" {
			return strings.Trim(
				strings.TrimSpace(value),
				`"'`,
			)
		}
	}

	return ""
}
