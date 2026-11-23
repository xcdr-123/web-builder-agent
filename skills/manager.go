package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Manager struct {
	root string
	mu   sync.RWMutex
}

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

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skill, err := Load(m.root, entry.Name())
		if err != nil {
			// 跳过无效 Skill，不影响其他 Skill。
			continue
		}

		result = append(result, skill)
	}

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
