package agent

// Message представляет сообщение в диалоге
type Message struct {
	Role    string // "user", "assistant", "system"
	Content string
}

// ToolCall представляет вызов инструмента
type ToolCall struct {
	ID    string
	Name  string
	Input map[string]interface{}
}

// ToolResult представляет результат выполнения инструмента
type ToolResult struct {
	ToolCallID string
	Content    string
	IsError    bool
}
