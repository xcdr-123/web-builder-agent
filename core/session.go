package core

type Session struct {
	Messages []Message
}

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

func (s *Session) AddMessage(message Message) {
	s.Messages = append(s.Messages, message)
}

func (s *Session) GetMessages() []Message {
	result := make([]Message, len(s.Messages))
	copy(result, s.Messages)
	return result
}

func (s *Session) Clear() {
	if len(s.Messages) > 0 {
		systemMessage := s.Messages[0]
		s.Messages = []Message{systemMessage}
	}
}
