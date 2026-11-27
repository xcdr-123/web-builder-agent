package core

// ContextManager 负责在每次模型请求前组装上下文：
// 固定的 system 提示 + 最新长期记忆与历史摘要 + 按预算裁剪后的会话历史。
type ContextManager struct {
	Session   *Session
	Memory    *Memory
	MaxTokens int
}

// NewContextManager 创建一个新的上下文管理器。
// 用于在每次模型请求前组装上下文，包括固定 system 提示、最新长期记忆与历史摘要、按预算裁剪后的会话历史。
func NewContextManager(session *Session, memory *Memory, maxTokens int) *ContextManager {
	return &ContextManager{
		Session:   session,
		Memory:    memory,
		MaxTokens: maxTokens,
	}
}

// Build 每次调用都会重新读取长期记忆，保证本轮写入的记忆在下一轮请求中可见。
func (c *ContextManager) Build() []Message {
	memoryContext := ""
	if c.Memory != nil {
		memoryContext = c.Memory.BuildContext()
	}

	return c.Session.ContextMessagesWithSystem(memoryContext, c.MaxTokens)
}
