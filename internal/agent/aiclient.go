package agent

import (
	"context"
)

// AIClient интерфейс для работы с различными AI провайдерами
type AIClient interface {
	ProcessTask(
		ctx context.Context,
		systemPrompt string,
		messages []Message,
		toolDefs interface{}, // Может быть разным для разных провайдеров
		toolResults []ToolResult,
	) (string, []ToolCall, error)
}

// ProviderType тип провайдера AI
type ProviderType string

const (
	ProviderZAI ProviderType = "zai"
)

// NewAIClient создает AI клиент в зависимости от типа провайдера
func NewAIClient(provider ProviderType, apiKey string, model string) (AIClient, error) {
	switch provider {
	case ProviderZAI:
		return NewZAIClient(apiKey, model)
	default:
		return NewZAIClient(apiKey, model) // По умолчанию z.ai
	}
}
