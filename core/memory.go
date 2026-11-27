package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// maxMemoryItems 限制每个记忆列表的最大长度，避免提示词无限膨胀。
	maxMemoryItems = 20

	// maxSummaryRunes 是对话摘要的硬上限（提示词建议 300 字，这里留出余量）。
	maxSummaryRunes = 500

	// maxItemRunes 限制单条记忆的最大字符数。
	maxItemRunes = 200

	// maxStateRunes 限制 current_project、next_step 等状态字段的最大字符数。
	maxStateRunes = 200
)

type MemoryData struct {
	Memory struct { // 长期记忆
		UserPreferences    []string `json:"user_preferences"`
		CodingPreferences  []string `json:"coding_preferences"`
		ProjectInformation []string `json:"project_information"`
	} `json:"memory"`

	Summary struct { // 对话摘要
		ConversationSummary string   `json:"conversation_summary"`
		CompletedTasks      []string `json:"completed_tasks"`
		PendingTasks        []string `json:"pending_tasks"`
	} `json:"summary"`

	Context struct { // 上下文
		CurrentProject string   `json:"current_project"`
		CurrentFiles   []string `json:"current_files"`
		NextStep       string   `json:"next_step"`
	} `json:"context"`
}

// MemoryUpdate 是一次对话结束后，由模型输出的记忆增量。
// 切片为 nil 表示本次不更新；空切片表示清空该列表。
// CurrentProject / NextStep 为 nil 表示不更新，指向空字符串表示清空。
type MemoryUpdate struct {
	ConversationSummary string   `json:"conversation_summary"`
	CompletedTasks      []string `json:"completed_tasks"`
	PendingTasks        []string `json:"pending_tasks"`
	UserPreferences     []string `json:"user_preferences"`
	CodingPreferences   []string `json:"coding_preferences"`
	ProjectInformation  []string `json:"project_information"`
	CurrentFiles        []string `json:"current_files"`
	CurrentProject      *string  `json:"current_project"`
	NextStep            *string  `json:"next_step"`
}

type Memory struct {
	mu   sync.Mutex
	path string
	Data MemoryData
}

// NewMemory 创建一个新的记忆实例，或从文件加载已有的记忆。
// 如果文件不存在，会初始化一个空的记忆实例。
func NewMemory(path string) (*Memory, error) {
	m := &Memory{
		path: path,
	}
	// 确保记忆文件所在目录存在，避免权限问题。
	// 如果目录不存在，会自动创建。
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)

	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}

		m.Data.Memory.UserPreferences = []string{}
		m.Data.Memory.CodingPreferences = []string{}
		m.Data.Memory.ProjectInformation = []string{}
		m.Data.Summary.CompletedTasks = []string{}
		m.Data.Summary.PendingTasks = []string{}
		m.Data.Context.CurrentFiles = []string{}

		if err := m.Save(); err != nil {
			return nil, err
		}

		return m, nil
	}

	if err := json.Unmarshal(data, &m.Data); err != nil {
		return nil, err
	}

	return m, nil
}

// Save 保存当前记忆到文件
func (m *Memory) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.saveLocked()
}

// saveLocked 实际保存记忆到文件，确保线程安全
func (m *Memory) saveLocked() error {
	data, err := json.MarshalIndent(m.Data, "", "    ")
	if err != nil {
		return err
	}

	tmp := m.path + ".tmp"

	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}

	return os.Rename(tmp, m.path)
}

// Snapshot 返回当前记忆的副本，用于构建提示词。
func (m *Memory) Snapshot() MemoryData {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.Data
}

// BuildContext 把长期记忆渲染成一段 system 提示词。
// 没有任何记忆时返回空字符串，调用方据此决定是否注入。
func (m *Memory) BuildContext() string {
	data := m.Snapshot()

	var b strings.Builder

	writeList := func(title string, items []string) {
		items = compactItems(items)
		if len(items) == 0 {
			return
		}

		b.WriteString("【")
		b.WriteString(title)
		b.WriteString("】\n")

		for _, item := range items {
			b.WriteString("- ")
			b.WriteString(item)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	writeList("用户偏好", data.Memory.UserPreferences)
	writeList("编码偏好", data.Memory.CodingPreferences)
	writeList("项目信息", data.Memory.ProjectInformation)
	writeList("已完成任务", data.Summary.CompletedTasks)
	writeList("待办任务", data.Summary.PendingTasks)

	if summary := truncateText(data.Summary.ConversationSummary, maxSummaryRunes); summary != "" {
		b.WriteString("【历史对话摘要】\n")
		b.WriteString(summary)
		b.WriteString("\n\n")
	}

	if project := truncateText(data.Context.CurrentProject, maxStateRunes); project != "" {
		b.WriteString("【当前项目】\n")
		b.WriteString(project)
		b.WriteString("\n\n")
	}

	writeList("当前文件", data.Context.CurrentFiles)

	if next := truncateText(data.Context.NextStep, maxStateRunes); next != "" {
		b.WriteString("【下一步】\n")
		b.WriteString(next)
		b.WriteString("\n")
	}

	content := strings.TrimSpace(b.String())
	if content == "" {
		return ""
	}

	return "以下是你从历史对话中积累的长期记忆，请在本次任务中利用并遵守：\n\n" + content
}

// ApplyUpdate 合并一次对话后的记忆更新并落盘。
// 偏好/项目信息取并集；任务列表以模型输出的完整结果为准，便于把已完成项从待办中移除。
func (m *Memory) ApplyUpdate(update MemoryUpdate) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if summary := truncateText(update.ConversationSummary, maxSummaryRunes); summary != "" {
		m.Data.Summary.ConversationSummary = summary
	}

	m.Data.Memory.UserPreferences = mergeItems(m.Data.Memory.UserPreferences, update.UserPreferences)
	m.Data.Memory.CodingPreferences = mergeItems(m.Data.Memory.CodingPreferences, update.CodingPreferences)
	m.Data.Memory.ProjectInformation = mergeItems(m.Data.Memory.ProjectInformation, update.ProjectInformation)

	if update.CompletedTasks != nil {
		m.Data.Summary.CompletedTasks = limitItems(compactItems(update.CompletedTasks))
	}

	if update.PendingTasks != nil {
		m.Data.Summary.PendingTasks = limitItems(compactItems(update.PendingTasks))
	}

	if update.CurrentProject != nil {
		m.Data.Context.CurrentProject = truncateText(*update.CurrentProject, maxStateRunes)
	}

	if update.CurrentFiles != nil {
		m.Data.Context.CurrentFiles = limitItems(compactItems(update.CurrentFiles))
	}

	if update.NextStep != nil {
		m.Data.Context.NextStep = truncateText(*update.NextStep, maxStateRunes)
	}

	return m.saveLocked()
}

// SetCurrentFiles 直接保存任务产出的文件列表，避免依赖模型是否主动输出该字段。
func (m *Memory) SetCurrentFiles(files []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Data.Context.CurrentFiles = limitItems(compactItems(files))
	return m.saveLocked()
}

// HistoryRecord 是一次已完成任务的历史记录。
type HistoryRecord struct {
	Time    string   `json:"time"`
	Request string   `json:"request"`
	Summary string   `json:"summary"`
	Files   []string `json:"files,omitempty"`
	Preview string   `json:"preview,omitempty"`
	Check   string   `json:"check,omitempty"`
	Status  string   `json:"status"`
}

// AppendHistory 追加一行任务历史到 memory/history.jsonl。
func (m *Memory) AppendHistory(record HistoryRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	historyPath := filepath.Join(filepath.Dir(m.path), "history.jsonl")

	file, err := os.OpenFile(historyPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.Write(append(data, '\n'))
	return err
}

// mergeItems 追加去重后的新条目，并保留最近的 maxMemoryItems 条。
func mergeItems(existing, incoming []string) []string {
	merged := compactItems(existing)
	seen := make(map[string]bool, len(merged))

	for _, item := range merged {
		seen[strings.ToLower(item)] = true
	}

	for _, item := range incoming {
		item = truncateText(item, maxItemRunes)
		if item == "" || seen[strings.ToLower(item)] {
			continue
		}

		seen[strings.ToLower(item)] = true
		merged = append(merged, item)
	}

	return limitItems(merged)
}

// compactItems 去掉空白项和重复项，保持原有顺序。
func compactItems(items []string) []string {
	result := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))

	for _, item := range items {
		item = truncateText(item, maxItemRunes)
		if item == "" || seen[strings.ToLower(item)] {
			continue
		}

		seen[strings.ToLower(item)] = true
		result = append(result, item)
	}

	return result
}

// limitItems 只保留最近的 maxMemoryItems 条。
func limitItems(items []string) []string {
	if len(items) <= maxMemoryItems {
		return items
	}

	return items[len(items)-maxMemoryItems:]
}

// truncateText 按字符数截断过长的记忆文本，超长时末尾补省略号。
func truncateText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return text
	}

	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	if limit == 1 {
		return "…"
	}

	return string(runes[:limit-1]) + "…"
}
