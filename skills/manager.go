package skills

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// maxResourceBytes 限制单次读取的资源大小，避免把超大文件塞进上下文。
const maxResourceBytes = 32 * 1024

type Manager struct {
	root string
	mu   sync.RWMutex
}

// NewManager 创建一个 Skill 管理器。
// 用于加载和管理指定 Skill 管理器的 Skill。
// root 是 Skill 目录的路径，必须是绝对路径。
// 如果 root 是一个符号链接，会自动解析到指向的目录。
func NewManager(root string) *Manager {
	return &Manager{
		root: root,
	}
}

// List 获取当前可用的 Skill。
func (m *Manager) List() ([]*Skill, error) {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return nil, fmt.Errorf("读取 Skill 目录失败: %w", err)
	}

	var result []*Skill
	// 遍历目录下的所有文件，筛选出目录（Skill 目录）。
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// 加载 Skill 目录下的所有文件，筛选出有效 Skill。
		skill, err := Load(m.root, entry.Name())
		if err != nil {
			// 跳过无效 Skill，不影响其他 Skill。
			continue
		}

		result = append(result, skill)
	}

	// 按名称排序，确保 Skill 列表是确定的。
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// Get 根据名称加载 Skill。
func (m *Manager) Get(name string) (*Skill, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return Load(m.root, name)
}

// ReadResource 读取 Skill 目录下的附加资源。
// relPath 必须是 skill_load 返回的资源清单中的相对路径。
func (m *Manager) ReadResource(name, relPath string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	skill, err := Load(m.root, name)
	if err != nil {
		return "", err
	}

	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return "", fmt.Errorf("资源路径不能为空")
	}

	// 拒绝绝对路径和盘符，统一使用相对 Skill 目录的路径。
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") ||
		strings.HasPrefix(relPath, `\`) || strings.Contains(relPath, ":") {
		return "", fmt.Errorf("资源路径必须是相对路径: %s", relPath)
	}

	cleaned := filepath.Clean(filepath.FromSlash(relPath))
	if cleaned == "." || cleaned == ".." ||
		strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("资源路径超出 Skill 目录: %s", relPath)
	}

	fullPath := filepath.Join(skill.Dir, cleaned)

	// 二次校验，防止清理后仍越界。
	rel, err := filepath.Rel(skill.Dir, fullPath)
	if err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("资源路径超出 Skill 目录: %s", relPath)
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		return "", fmt.Errorf("资源不存在: %s", relPath)
	}
	if info.IsDir() {
		return "", fmt.Errorf("资源是目录，不能直接读取: %s", relPath)
	}

	return readResourceFile(fullPath, info.Size())
}

// readResourceFile 读取文本资源，二进制和超大文件会被拒绝或截断。
func readResourceFile(path string, size int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("读取资源失败: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxResourceBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取资源失败: %w", err)
	}

	if len(data) == 0 {
		return "(资源为空)", nil
	}

	// 含 NUL 字节的文件视为二进制，不直接塞进上下文。
	if bytes.IndexByte(data, 0) >= 0 {
		return fmt.Sprintf(
			"(二进制资源，%d 字节，无法直接读取；如需使用请通过文件操作工具处理)",
			size,
		), nil
	}

	truncated := len(data) > maxResourceBytes
	if truncated {
		data = data[:maxResourceBytes]
	}

	content := string(data)
	if truncated {
		content = strings.ToValidUTF8(content, "")
		content += fmt.Sprintf(
			"\n\n...(资源过大，已截断；完整大小 %d 字节)",
			size,
		)
	}

	return content, nil
}

// Describe 返回可用 Skill 的名称和描述。
func (m *Manager) Describe() (string, error) {
	list, err := m.List()
	if err != nil {
		return "", err
	}

	if len(list) == 0 {
		return "当前没有可用的 Skill。", nil
	}

	var builder strings.Builder

	for _, skill := range list {
		fmt.Fprintf(
			&builder,
			"- %s: %s\n",
			skill.Name,
			skill.Description,
		)
	}

	return builder.String(), nil
}

// Root 返回 Skill 根目录。
func (m *Manager) Root() string {
	return filepath.Clean(m.root)
}
