package skills

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// maxListedResources 限制单个 Skill 最多列出的资源数量，避免清单本身过长。
const maxListedResources = 100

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
		Dir:     filepath.Dir(skillPath),
	}
	// 解析 Skill 内容中的描述。
	skill.Description = parseDescription(content)
	// 如果没有解析到描述，使用默认描述。
	if skill.Description == "" {
		skill.Description = "专业能力: " + name
	}
	// 列出 Skill 目录下除 SKILL.md 外的文件。
	skill.Resources = scanResources(skill.Dir)

	return skill, nil
}

// scanResources 列出 Skill 目录下除 SKILL.md 外的文件。
// 只做清单，不读取内容，供 skill_resource 按需加载。
func scanResources(dir string) []Resource {
	var resources []Resource

	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		name := entry.Name()

		// 跳过隐藏文件和目录（如 .git）。
		if name != "." && strings.HasPrefix(name, ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if entry.IsDir() {
			return nil
		}

		// 跳过符号链接，避免越出 Skill 目录。
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}

		if path == filepath.Join(dir, "SKILL.md") {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return nil
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}

		resources = append(resources, Resource{
			Path: filepath.ToSlash(rel),
			Size: info.Size(),
		})

		if len(resources) >= maxListedResources {
			return filepath.SkipAll
		}

		return nil
	})

	sort.Slice(resources, func(i, j int) bool {
		return resources[i].Path < resources[j].Path
	})

	return resources
}

// parseDescription 简单读取 YAML Front Matter 中的 description。
func parseDescription(content string) string {
	lines := strings.Split(content, "\n")

	// 跳过文件开头的空行，避免 Front Matter 前面有空行时解析失败。
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	lines = lines[start:]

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
