package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// taskOutputDir 是网页生成工具的默认输出目录。
const taskOutputDir = "workspace/generated"

// TaskAction 记录任务中执行过的一步工具调用。
type TaskAction struct {
	Tool    string
	Summary string
	Success bool
}

// TaskState 是单个用户任务的短期工作记忆。
type TaskState struct {
	Request    string
	StartedAt  time.Time
	Completed  bool
	Files      []string
	PreviewURL string
	Actions    []TaskAction
	Check      string
}

// NewTaskState 创建一个新的任务状态。
// 用于记录用户任务的短期工作记忆，包括请求、开始时间、文件产出等。
func NewTaskState(request string) *TaskState {
	return &TaskState{
		Request:   request,
		StartedAt: time.Now(),
	}
}

// AddFile 记录任务产出的文件，自动去重。
func (t *TaskState) AddFile(name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." {
		return
	}

	for _, existing := range t.Files {
		if existing == name {
			return
		}
	}

	t.Files = append(t.Files, name)
}

// RecordToolCall 从工具名和参数中提取任务状态。
func (t *TaskState) RecordToolCall(name, args, result string, success bool) {
	summary := name

	switch name {
	case "skill_load":
		var input struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(args), &input)
		if input.Name != "" {
			summary = "加载 Skill: " + input.Name
		}

	case "web_generator":
		var input struct {
			HTMLFile string `json:"html_file"`
			CSSFile  string `json:"css_file"`
			JSFile   string `json:"js_file"`
		}
		_ = json.Unmarshal([]byte(args), &input)
		htmlFile := defaultIfEmpty(input.HTMLFile, "index.html")
		cssFile := defaultIfEmpty(input.CSSFile, "style.css")
		jsFile := defaultIfEmpty(input.JSFile, "script.js")
		t.AddFile(htmlFile)
		t.AddFile(cssFile)
		t.AddFile(jsFile)
		summary = fmt.Sprintf("生成网页 %s（%s、%s）", htmlFile, cssFile, jsFile)

	case "file_manager":
		var input struct {
			Action   string `json:"action"`
			Filename string `json:"filename"`
		}
		_ = json.Unmarshal([]byte(args), &input)
		if input.Action == "write" && input.Filename != "" {
			t.AddFile(input.Filename)
			summary = "写入文件 " + input.Filename
		}

	case "start_preview":
		if pageURL := extractURL(result); pageURL != "" {
			t.PreviewURL = pageURL
			summary = "启动预览 " + pageURL
		}

	default:
		// MCP filesystem 只有写类工具才产出文件。
		switch name {
		case "mcp_filesystem__write_file",
			"mcp_filesystem__append_file",
			"mcp_filesystem__edit_file":
			var input struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal([]byte(args), &input)
			if input.Path != "" {
				t.AddFile(input.Path)
				summary = name + " " + input.Path
			}

		case "mcp_filesystem__copy_file", "mcp_filesystem__move_file":
			var input struct {
				Source      string `json:"source"`
				Destination string `json:"destination"`
			}
			_ = json.Unmarshal([]byte(args), &input)
			if input.Destination != "" {
				t.AddFile(input.Destination)
				summary = name + " " + input.Destination
			}
		}
	}

	t.Actions = append(t.Actions, TaskAction{
		Tool:    name,
		Summary: summary,
		Success: success,
	})
}

// CheckOutput 检查任务产出的文件是否存在、是否为空、HTML 结构是否正常。
func (t *TaskState) CheckOutput() string {
	if len(t.Files) == 0 {
		t.Check = "本次任务未写入文件"
		return t.Check
	}

	var okFiles []string
	var problems []string

	for _, file := range t.Files {
		fullPath := file
		if !filepath.IsAbs(fullPath) {
			fullPath = filepath.Join(taskOutputDir, filepath.FromSlash(file))
		}

		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			problems = append(problems, file+"（不存在）")
			continue
		}
		if info.Size() == 0 && strings.HasSuffix(strings.ToLower(file), ".html") {
			problems = append(problems, file+"（空文件）")
			continue
		}

		if strings.HasSuffix(strings.ToLower(file), ".html") {
			data, err := os.ReadFile(fullPath)
			if err != nil || !strings.Contains(strings.ToLower(string(data)), "<html") {
				problems = append(problems, file+"（缺少 HTML 结构）")
				continue
			}
		}

		okFiles = append(okFiles, file)
	}

	if len(problems) == 0 {
		t.Check = fmt.Sprintf("检查通过：%d 个文件正常", len(okFiles))
	} else {
		t.Check = fmt.Sprintf(
			"检查完成：%d 个正常，%d 个异常（%s）",
			len(okFiles),
			len(problems),
			strings.Join(problems, "、"),
		)
	}

	return t.Check
}

// Summary 生成确定性的任务摘要，作为长期记忆提取的输入。
func (t *TaskState) Summary(finalReply string) string {
	var builder strings.Builder

	fmt.Fprintf(&builder, "用户需求：%s\n", t.Request)

	if len(t.Files) > 0 {
		fmt.Fprintf(&builder, "产出文件：%s\n", strings.Join(t.Files, "、"))
	}
	if t.PreviewURL != "" {
		fmt.Fprintf(&builder, "预览地址：%s\n", t.PreviewURL)
	}
	if len(t.Actions) > 0 {
		builder.WriteString("执行步骤：\n")
		for i, action := range t.Actions {
			state := "成功"
			if !action.Success {
				state = "失败"
			}
			fmt.Fprintf(&builder, "%d. %s（%s）\n", i+1, action.Summary, state)
		}
	}
	if t.Check != "" {
		fmt.Fprintf(&builder, "网页检查：%s\n", t.Check)
	}
	if strings.TrimSpace(finalReply) != "" {
		fmt.Fprintf(&builder, "助手最终回复：%s\n", truncateRunes(finalReply, 500))
	}

	return truncateRunes(builder.String(), 2000)
}

func defaultIfEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// extractURL 从工具结果中提取第一个 http(s) 地址。
func extractURL(text string) string {
	for _, field := range strings.Fields(text) {
		if strings.HasPrefix(field, "http://") || strings.HasPrefix(field, "https://") {
			return strings.TrimRight(field, "，。,.；;)")
		}
	}
	return ""
}
