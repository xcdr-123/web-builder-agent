package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"web-builder-agent/tools"
)

type Agent struct {
	APIKey   string
	BaseURL  string
	Model    string
	Client   *http.Client
	Registry *tools.Registry
	Session  *Session
	Memory   *Memory
}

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

	return &Agent{
		APIKey:  apiKey,
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
		Client: &http.Client{
			Timeout: 120 * time.Second,
		},
		Registry: registry,
		Session:  session,
		Memory:   memory,
	}
}

// buildTools 构建模型调用的工具列表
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

// callLLM 调用模型获取响应（带会话历史与工具）
func (a *Agent) callLLM(ctx context.Context) (Message, error) {
	return a.request(ctx, a.Session.GetMessages(), a.buildTools(), "auto")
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
	// 构建 HTTP 请求
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		a.BaseURL+"/chat/completions",
		bytes.NewReader(data),
	)
	// 检查请求是否成功
	if err != nil {
		return Message{}, err
	}
	// 设置请求头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.APIKey)
	// 发送请求
	resp, err := a.Client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Message{}, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Message{}, fmt.Errorf(
			"模型 API 错误，状态码 %d: %s",
			resp.StatusCode,
			string(body),
		)
	}

	var result chatResponse

	if err := json.Unmarshal(body, &result); err != nil {
		return Message{}, err
	}

	if len(result.Choices) == 0 {
		return Message{}, fmt.Errorf("模型没有返回内容")
	}
	// 返回模型响应
	return result.Choices[0].Message, nil
}

// Chat 与模型进行对话
func (a *Agent) Chat(
	ctx context.Context,
	userInput string,
) (string, error) {
	// 保存用户输入
	a.Session.AddMessage(Message{
		Role:    "user",
		Content: userInput,
	})

	// 限制单次任务中的工具调用轮数，Agent执行循环
	for i := 0; i < 8; i++ {
		// 调用模型获取响应
		response, err := a.callLLM(ctx)
		if err != nil {
			return "", err
		}
		// 保存模型响应到会话记录
		a.Session.AddMessage(response)

		// 模型没有要求调用工具，说明本轮完成
		if len(response.ToolCalls) == 0 {
			a.updateMemory(ctx, userInput, response.Content)

			return response.Content, nil
		}

		// 执行模型要求的工具
		for _, call := range response.ToolCalls {

			result, err := a.Registry.Execute(
				ctx,
				call.Function.Name,
				json.RawMessage(call.Function.Arguments),
			)

			if err != nil {
				result = "工具执行失败: " + err.Error()
			}
			// 保存工具执行结果到会话记录
			a.Session.AddMessage(Message{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    result,
			})
		}
	}

	return "", fmt.Errorf("超过单次任务最大工具调用轮数")
}

// updateMemory 用模型把本轮对话压缩进长期记忆。
// 摘要失败时保持已有记忆不变，不影响用户本轮结果。
func (a *Agent) updateMemory(ctx context.Context, userInput, reply string) {
	if a.Memory == nil {
		return
	}

	update, err := a.summarizeConversation(ctx, userInput, reply)
	if err != nil {
		return
	}

	_ = a.Memory.ApplyUpdate(update)
}

// summarizeConversation 让模型合并「已有长期记忆」与「本轮对话」。
func (a *Agent) summarizeConversation(
	ctx context.Context,
	userInput, reply string,
) (MemoryUpdate, error) {
	var update MemoryUpdate

	existing, err := json.MarshalIndent(a.Memory.Snapshot(), "", "  ")
	if err != nil {
		return update, err
	}

	content := fmt.Sprintf(
		"【已有长期记忆】\n%s\n\n【本轮用户输入】\n%s\n\n【本轮助手最终回复】\n%s",
		string(existing),
		truncateRunes(userInput, 1000),
		truncateRunes(reply, 2000),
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
