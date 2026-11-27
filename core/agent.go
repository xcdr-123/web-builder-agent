package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"web-builder-agent/tools"
)

// 单次任务允许的最大工具调用轮数。
const maxToolRounds = 16

// 彩色终端输出辅助
var (
	colorReset  = "\033[0m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorGray   = "\033[90m"
)

// EnableColors 在不支持 ANSI 的输出上自动禁用颜色码。
func EnableColors() {
	fi, err := os.Stdout.Stat()
	if err != nil || (fi.Mode()&os.ModeCharDevice) == 0 {
		// 输出不是终端（被管道重定向等），禁用颜色
		colorReset = ""
		colorCyan = ""
		colorGreen = ""
		colorYellow = ""
		colorGray = ""
	}
}

// humanDuration 把耗时格式化成适合终端显示的字符串。
// 超短耗时用 "<50ms" 避免显示 "0s"，较长耗时保留两位小数。
func humanDuration(d time.Duration) string {
	if d < 50*time.Millisecond {
		return "<50ms"
	}
	if d < time.Second {
		return d.Round(10 * time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}

// status 输出状态信息，带颜色。
// 用于显示智能体的当前操作，如加载 Skill、生成 HTML 等。
func status(format string, args ...interface{}) {
	fmt.Printf("%s▶ %s%s\n", colorCyan, fmt.Sprintf(format, args...), colorReset)
}

// success 输出成功信息，带颜色。
// 用于显示智能体成功完成任务，如加载 Skill、生成 HTML 等。
func success(format string, args ...interface{}) {
	fmt.Printf("%s✔ %s%s\n", colorGreen, fmt.Sprintf(format, args...), colorReset)
}

// info 输出信息，带颜色。
// 用于显示智能体的普通信息，如加载 Skill、生成 HTML 等。
func info(format string, args ...interface{}) {
	fmt.Printf("%s  %s%s\n", colorGray, fmt.Sprintf(format, args...), colorReset)
}

// warn 输出警告信息，带颜色。
// 用于显示智能体的警告信息，如加载 Skill 时发现资源缺失。
func warn(format string, args ...interface{}) {
	fmt.Printf("%s⚠ %s%s\n", colorYellow, fmt.Sprintf(format, args...), colorReset)
}

type Agent struct {
	APIKey           string
	BaseURL          string
	Model            string
	Client           *http.Client
	Registry         *tools.Registry
	Session          *Session
	Memory           *Memory
	Context          *ContextManager
	MaxContextTokens int

	summaryCh   chan memoryJob
	summaryWG   sync.WaitGroup
	summaryOnce sync.Once

	completionMu sync.Mutex
	lastDone     chan struct{}
}

// memoryJob 是一次待完成的收尾任务。
type memoryJob struct {
	userInput string
	reply     string
	task      *TaskState
	done      chan struct{}
}

// summaryTimeout 是后台记忆摘要的独立超时，不受单轮对话 ctx 影响。
const summaryTimeout = 60 * time.Second

type chatRequest struct {
	Model      string        `json:"model"`
	Messages   []Message     `json:"messages"`
	Tools      []interface{} `json:"tools,omitempty"`
	ToolChoice string        `json:"tool_choice,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

// 创建一个新智能体
func NewAgent(
	apiKey, baseURL, model string,
	registry *tools.Registry,
	session *Session,
	memory *Memory,
) *Agent {

	agent := &Agent{
		APIKey:  apiKey,                          // 模型 API 密钥
		BaseURL: strings.TrimRight(baseURL, "/"), // 娡型 API 基础 URL
		Model:   model,                           // 模型名称
		Client: &http.Client{ // HTTP 客户端
			Timeout: 300 * time.Second, // 请求超时时间
		},
		Registry:         registry,                 // 工具注册器
		Session:          session,                  // 当前会话实例
		Memory:           memory,                   // 长期记忆实例
		MaxContextTokens: DefaultMaxContextTokens,  // 上下文最大令牌数
		summaryCh:        make(chan memoryJob, 16), // 记忆摘要通道
	}

	// Context Manager 在每次请求前重新读取长期记忆并组装上下文。
	agent.Context = NewContextManager(session, memory, DefaultMaxContextTokens)
	// 启动记忆摘要线程，负责后台生成记忆摘要。
	go agent.memoryWorker()

	return agent
}

// buildTools 构建模型调用的工具列表 ，包含所有注册的工具名称、描述和参数定义
func (a *Agent) buildTools() []interface{} {
	var result []interface{}

	for _, tool := range a.Registry.List() {
		result = append(result, map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name":        tool.Name(),
				"description": tool.Description(),
				"parameters":  tool.Parameters(),
			},
		})
	}

	return result
}

// callLLM 调用模型获取响应（带最新长期记忆、会话历史与工具），并返回模型回复。
func (a *Agent) callLLM(ctx context.Context) (Message, error) {
	return a.request(ctx, a.Context.Build(), a.buildTools(), "auto")
}

// request 向模型发起一次请求
func (a *Agent) request(
	ctx context.Context,
	messages []Message,
	toolList []interface{},
	toolChoice string,
) (Message, error) {
	// 构建请求体
	requestBody := chatRequest{
		Model:      a.Model, // 模型名称
		Messages:   messages,
		Tools:      toolList,
		ToolChoice: toolChoice,
	}

	// 序列化请求体
	data, err := json.Marshal(requestBody)
	if err != nil {
		return Message{}, err
	}

	// 超时或 5xx 时最多重试一次；每次重试都要重新构造请求体读取器。
	const maxAttempts = 2
	var lastErr error
	// 重试机制，最多重试 maxAttempts 次，每次重试前等待 1 秒。
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			a.BaseURL+"/chat/completions",
			bytes.NewReader(data),
		)
		if err != nil {
			return Message{}, err
		}
		// 设置请求头，指定模型 API 密钥。
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+a.APIKey)
		// 发送请求，获取模型响应。
		resp, err := a.Client.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return Message{}, ctx.Err()
			}
			if attempt < maxAttempts && isRetryableError(err) {
				warn("模型请求失败（%v），1 秒后重试…", err)
				if !sleepWithContext(ctx, time.Second) {
					return Message{}, ctx.Err()
				}
				continue
			}
			return Message{}, err
		}
		// 读取模型响应体，确保响应体被正确关闭。
		// 避免资源泄漏。
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			if ctx.Err() != nil {
				return Message{}, ctx.Err()
			}
			if attempt < maxAttempts {
				warn("读取模型响应失败（%v），1 秒后重试…", readErr)
				if !sleepWithContext(ctx, time.Second) {
					return Message{}, ctx.Err()
				}
				continue
			}
			return Message{}, readErr
		}

		// 服务端 5xx 视为可重试的临时错误。
		if resp.StatusCode >= 500 && attempt < maxAttempts {
			warn("模型服务返回 %d，1 秒后重试…", resp.StatusCode)
			if !sleepWithContext(ctx, time.Second) {
				return Message{}, ctx.Err()
			}
			continue
		}
		// 检查模型响应状态码是否正常。
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return Message{}, fmt.Errorf(
				"模型 API 错误，状态码 %d: %s",
				resp.StatusCode,
				string(body),
			)
		}

		var result chatResponse
		// 解析模型响应体，确保符合预期格式。
		if err := json.Unmarshal(body, &result); err != nil {
			return Message{}, err
		}
		// 检查模型响应是否包含有效内容。
		// 避免空指针异常。
		if len(result.Choices) == 0 {
			return Message{}, fmt.Errorf("模型没有返回内容")
		}

		// 返回模型响应，包含模型回复和工具调用信息。
		// 用于后续的收尾流水线和用户交互。
		return result.Choices[0].Message, nil
	}

	return Message{}, lastErr
}

// isRetryableError 判断错误是否属于可重试的临时网络错误。
func isRetryableError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}

	return false
}

// sleepWithContext 等待指定时间，上下文取消时提前返回 false。
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// Chat 与模型进行对话。onReply 在拿到最终回复时立即调用，
// 之后才会进入收尾流水线，保证终端顺序是“回复 → 收尾 → 下一个提示符”。
func (a *Agent) Chat(
	ctx context.Context,
	userInput string,
	onReply func(string),
) (string, error) {
	// 保存用户输入
	status("保存用户消息")
	a.Session.AddMessage(Message{
		Role:    "user",
		Content: userInput,
	})

	// 读取长期记忆由 Context Manager 在每次请求前完成
	status("读取长期记忆与历史摘要（每轮刷新）")

	// 建立本次任务的工作记忆
	task := NewTaskState(userInput)
	status("建立任务状态")
	info("任务状态已建立：%s", previewText(userInput, 60))

	// 记录本轮已经执行过的工具，便于达到上限时告诉用户做到哪一步
	var actions []string

	// 限制单次任务中的工具调用轮数，Agent执行循环
	for i := 0; i < maxToolRounds; i++ {
		status("思考中…（第 %d 轮）", i+1)

		// 调用模型获取响应
		llmStart := time.Now()
		response, err := a.callLLM(ctx)
		llmCost := humanDuration(time.Since(llmStart))
		if err != nil {
			fmt.Println()
			return "", err
		}
		// 保存模型响应到会话记录
		a.Session.AddMessage(response)

		// 模型没有要求调用工具，说明本轮完成
		if len(response.ToolCalls) == 0 {
			info("模型返回最终回复（耗时 %s）", llmCost)

			// 先打印回复，再进入收尾流水线
			if onReply != nil {
				onReply(response.Content)
			}

			task.Completed = true
			a.enqueueTaskCompletion(userInput, response.Content, task)

			return response.Content, nil
		}

		// 模型在调用工具前可能有自己的说明，展示出来
		if text := previewText(response.Content, 240); text != "" {
			info("模型说明: %s", text)
		}

		// 打印工具调用列表
		if len(response.ToolCalls) == 1 {
			info("模型决定调用 1 个工具（LLM 耗时 %s）", llmCost)
		} else {
			info("模型决定调用 %d 个工具（LLM 耗时 %s）", len(response.ToolCalls), llmCost)
		}

		// 执行模型要求的工具
		for idx, call := range response.ToolCalls {
			a.executeToolCall(ctx, call, idx+1, len(response.ToolCalls), task)
			actions = append(actions, call.Function.Name)
		}

		// 每轮工具执行后更新任务状态
		info(
			"任务状态已更新：%d 个动作，%d 个产出文件",
			len(task.Actions),
			len(task.Files),
		)
		fmt.Println()
	}

	if len(actions) == 0 {
		return "", fmt.Errorf("已达到单次任务最大工具调用轮数（%d）", maxToolRounds)
	}

	return "", fmt.Errorf(
		"已达到单次任务最大工具调用轮数（%d），本轮已执行：%s；可输入『继续』接着完成",
		maxToolRounds,
		strings.Join(actions, "、"),
	)
}

// executeToolCall 执行单个工具调用并打印完整过程：参数、耗时、结果摘要。
func (a *Agent) executeToolCall(ctx context.Context, call ToolCall, index, total int, task *TaskState) {
	// 对 skill_load 这种关键工具，额外提示正在加载哪个 Skill
	var hint string
	if call.Function.Name == "skill_load" {
		var args struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err == nil && args.Name != "" {
			hint = " → 加载 Skill: " + args.Name
		}
	}

	if total > 1 {
		status("调用工具 (%d/%d): %s%s", index, total, call.Function.Name, hint)
	} else {
		status("调用工具: %s%s", call.Function.Name, hint)
	}
	if args := summarizeToolArgs(call.Function.Arguments, 80); args != "" {
		info("参数: %s", args)
	}

	start := time.Now()
	result, err := a.Registry.Execute(
		ctx,
		call.Function.Name,
		json.RawMessage(call.Function.Arguments),
	)
	cost := humanDuration(time.Since(start))

	if err != nil {
		warn("%s 执行失败（耗时 %s）: %v", call.Function.Name, cost, err)
		result = "工具执行失败: " + err.Error()
	} else {
		success("%s 执行完成（耗时 %s）", call.Function.Name, cost)
		if preview := previewText(result, 300); preview != "" {
			info("结果: %s", preview)
		}
	}

	// 记录到本次任务的工作记忆
	task.RecordToolCall(
		call.Function.Name,
		call.Function.Arguments,
		result,
		err == nil,
	)

	// 保存工具执行结果到会话记录
	a.Session.AddMessage(Message{
		Role:       "tool",
		ToolCallID: call.ID,
		Content:    result,
	})
}

// previewText 把多行文本压成单行并截断，用于终端预览。
func previewText(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	return truncateRunes(s, limit)
}

// summarizeToolArgs 把工具参数 JSON 压成一行 key=value 摘要。
// 长字符串只展示前 limit 个字符，并标注原始长度。
func summarizeToolArgs(raw string, limit int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return ""
	}

	var m map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return previewText(raw, limit)
	}

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			flat := previewText(v, limit)
			if len([]rune(v)) > limit {
				parts = append(parts, fmt.Sprintf("%s=%q(共 %d 字)", k, flat, len([]rune(v))))
			} else {
				parts = append(parts, fmt.Sprintf("%s=%q", k, flat))
			}
		default:
			b, _ := json.Marshal(v)
			parts = append(parts, k+"="+truncateRunes(string(b), limit))
		}
	}
	return strings.Join(parts, ", ")
}

// enqueueTaskCompletion 把任务收尾流水线放入后台队列，立即返回，不阻塞用户回复。
func (a *Agent) enqueueTaskCompletion(userInput, reply string, task *TaskState) {
	if a.Memory == nil || task == nil {
		return
	}

	done := make(chan struct{})
	a.completionMu.Lock()
	a.lastDone = done
	a.completionMu.Unlock()

	a.summaryWG.Add(1)

	select {
	case a.summaryCh <- memoryJob{userInput: userInput, reply: reply, task: task, done: done}:
	default:
		close(done)
		a.summaryWG.Done()
		a.completionMu.Lock()
		if a.lastDone == done {
			a.lastDone = nil
		}
		a.completionMu.Unlock()
		log.Println("收尾流水线队列已满，跳过本轮记忆与历史保存")
	}
}

// memoryWorker 串行消费收尾任务，确保记忆和历史按对话顺序写入，不阻塞用户回复。
func (a *Agent) memoryWorker() {
	for job := range a.summaryCh {
		a.completeTask(job)
		if job.done != nil {
			close(job.done)
		}
		a.summaryWG.Done()
	}
}

// WaitCompletion 等待最近一次收尾任务完成。
// 返回 false 表示超时，任务仍在后台继续。
func (a *Agent) WaitCompletion(timeout time.Duration) bool {
	a.completionMu.Lock()
	done := a.lastDone
	a.completionMu.Unlock()

	if done == nil {
		return true
	}

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// completeTask 执行任务完成后的流水线：
// 检查网页 → 保存任务完成状态 → 生成任务摘要 → 提取长期记忆 → 保存历史记录。
func (a *Agent) completeTask(job memoryJob) {
	ctx, cancel := context.WithTimeout(context.Background(), summaryTimeout)
	defer cancel()

	start := time.Now()

	// 1. 检查网页
	status("检查网页输出")
	check := job.task.CheckOutput()
	switch {
	case strings.HasPrefix(check, "检查通过"):
		success("%s", check)
	case check == "本次任务未写入文件":
		info("%s", check)
	default:
		warn("%s", check)
	}

	// 2. 保存任务完成状态
	if err := a.Memory.SetCurrentFiles(job.task.Files); err != nil {
		warn("保存任务完成状态失败: %v", err)
	} else {
		success("任务完成状态已保存（%d 个文件）", len(job.task.Files))
	}

	// 3. 生成任务摘要
	status("生成任务摘要")
	taskSummary := job.task.Summary(job.reply)
	success("任务摘要已生成（%d 字）", len([]rune(taskSummary)))

	// 4. 提取长期记忆
	status("提取值得保存的长期记忆")
	update, err := a.extractMemory(ctx, taskSummary)
	if err != nil {
		warn("提取长期记忆失败: %v", err)
	} else if err := a.Memory.ApplyUpdate(update); err != nil {
		warn("保存长期记忆失败: %v", err)
	} else {
		success("长期记忆已更新")
	}

	// 5. 保存历史记录
	status("保存历史记录")
	record := HistoryRecord{
		Time:    time.Now().Format(time.RFC3339),
		Request: job.userInput,
		Summary: taskSummary,
		Files:   job.task.Files,
		Preview: job.task.PreviewURL,
		Check:   check,
		Status:  "completed",
	}
	if err := a.Memory.AppendHistory(record); err != nil {
		warn("保存历史记录失败: %v", err)
	} else {
		success("历史记录已追加到 memory/history.jsonl")
	}

	info("完成流水线结束（耗时 %s）", humanDuration(time.Since(start)))
}

// extractMemory 让模型从任务摘要中提取值得长期保存的信息。
func (a *Agent) extractMemory(ctx context.Context, taskSummary string) (MemoryUpdate, error) {
	var update MemoryUpdate

	existing, err := json.MarshalIndent(a.Memory.Snapshot(), "", "  ")
	if err != nil {
		return update, err
	}

	content := fmt.Sprintf(
		"【已有长期记忆】\n%s\n\n【本轮任务摘要】\n%s",
		string(existing),
		truncateRunes(taskSummary, 3000),
	)

	response, err := a.request(ctx, []Message{
		{Role: "system", Content: SummaryPrompt},
		{Role: "user", Content: content},
	}, nil, "")
	if err != nil {
		return update, err
	}

	if err := json.Unmarshal([]byte(extractJSON(response.Content)), &update); err != nil {
		return update, err
	}

	return update, nil
}

// Close 停止接收新的收尾任务，并等待队列中的任务完成。
// 超时返回 false，未完成的任务会被放弃，不影响已经返回的对话结果。
func (a *Agent) Close(timeout time.Duration) bool {
	a.summaryOnce.Do(func() {
		close(a.summaryCh)
	})

	done := make(chan struct{})
	go func() {
		a.summaryWG.Wait()
		close(done)
	}()

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// extractJSON 去掉模型可能添加的 Markdown 代码块，只保留 JSON 对象。
func extractJSON(content string) string {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")

	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")

	if start < 0 || end <= start {
		return content
	}

	return content[start : end+1]
}

// truncateRunes 按字符数截断，避免把超长内容发给模型。
func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}

	return string(runes[:limit]) + "\n...(内容过长，已截断)"
}
