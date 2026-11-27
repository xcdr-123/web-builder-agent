package core

import "strings"

const (
	// DefaultMaxContextTokens 是单次请求中历史消息的估算 token 上限。
	// 工具定义和模型输出不计入这个预算。
	DefaultMaxContextTokens = 24000

	// messageTokenOverhead 是每条消息除内容外的结构开销估算。
	messageTokenOverhead = 4
)

type Session struct {
	Messages []Message
}

// NewSession 创建一个新的会话
// systemPrompt 会话的系统提示
func NewSession(systemPrompt string) *Session {
	return &Session{
		Messages: []Message{
			{
				Role:    "system",
				Content: systemPrompt,
			},
		},
	}
}

// AddMessage 添加一条消息到会话
// message 要添加的消息
func (s *Session) AddMessage(message Message) {
	s.Messages = append(s.Messages, message)
}

// GetMessages 获取会话中的所有消息
func (s *Session) GetMessages() []Message {
	result := make([]Message, len(s.Messages))
	copy(result, s.Messages)
	return result
}

// Clear 清空会话中的所有消息，保留系统提示
func (s *Session) Clear() {
	if len(s.Messages) > 0 {
		systemMessage := s.Messages[0]
		s.Messages = []Message{systemMessage}
	}
}

// ContextMessages 返回用于单次模型请求的消息列表。
// 所有 system 消息始终保留；其余消息按“轮”（从一条 user 消息到下一条 user 之前）
// 从旧到新裁剪，直到估算 token 不超过 maxTokens。最近一轮始终保留。
func (s *Session) ContextMessages(maxTokens int) []Message {
	return trimMessages(s.GetMessages(), maxTokens)
}

// ContextMessagesWithSystem 在固定 system 消息之后插入一条动态 system 消息，
// 再按预算裁剪。用于每次请求前注入最新的长期记忆。
func (s *Session) ContextMessagesWithSystem(extraSystem string, maxTokens int) []Message {
	if strings.TrimSpace(extraSystem) == "" {
		return s.ContextMessages(maxTokens)
	}

	messages := s.GetMessages()

	insertAt := 0
	for insertAt < len(messages) && messages[insertAt].Role == "system" {
		insertAt++
	}

	withExtra := make([]Message, 0, len(messages)+1)
	withExtra = append(withExtra, messages[:insertAt]...)
	withExtra = append(withExtra, Message{
		Role:    "system",
		Content: extraSystem,
	})
	withExtra = append(withExtra, messages[insertAt:]...)

	return trimMessages(withExtra, maxTokens)
}

// trimMessages 对一组消息做预算裁剪，规则见 ContextMessages。
func trimMessages(messages []Message, maxTokens int) []Message {
	if maxTokens <= 0 {
		return messages
	}

	systems := make([]Message, 0, 3)
	turns := make([][]Message, 0, len(messages))

	for _, message := range messages {
		if message.Role == "system" {
			systems = append(systems, message)
			continue
		}

		if message.Role == "user" || len(turns) == 0 {
			turns = append(turns, []Message{message})
			continue
		}

		turns[len(turns)-1] = append(turns[len(turns)-1], message)
	}

	used := 0
	for _, message := range systems {
		used += estimateMessageTokens(message)
	}
	for _, turn := range turns {
		for _, message := range turn {
			used += estimateMessageTokens(message)
		}
	}

	start := 0
	for used > maxTokens && len(turns)-start > 1 {
		for _, message := range turns[start] {
			used -= estimateMessageTokens(message)
		}
		start++
	}

	result := make([]Message, 0, len(systems)+len(messages))
	result = append(result, systems...)
	for _, turn := range turns[start:] {
		result = append(result, turn...)
	}

	return result
}

// estimateMessageTokens 粗略估算一条消息的 token 数。
// 中文按 1 字 1 token、ASCII 按 4 字符 1 token 计算，只用于控制上下文预算。
func estimateMessageTokens(message Message) int {
	tokens := messageTokenOverhead
	tokens += estimateTextTokens(message.Role)
	tokens += estimateTextTokens(message.Content)

	for _, call := range message.ToolCalls {
		tokens += messageTokenOverhead
		tokens += estimateTextTokens(call.Function.Name)
		tokens += estimateTextTokens(call.Function.Arguments)
	}

	return tokens
}

// estimateTextTokens 粗略估算文本的 token 数。
// 中文按 1 字 1 token、ASCII 按 4 字符 1 token 计算，只用于控制上下文预算。
func estimateTextTokens(text string) int {
	if text == "" {
		return 0
	}

	ascii, wide := 0, 0
	for _, r := range text {
		if r < 0x80 {
			ascii++
			continue
		}
		wide++
	}

	tokens := wide + ascii/4
	if tokens == 0 {
		tokens = 1
	}
	return tokens
}
