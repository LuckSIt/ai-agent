package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"ai-agent/internal/tools"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// ZAIClient обертка для работы с z.ai API (GLM-4.6 через Anthropic-совместимый API)
// Реализует интерфейс AIClient
type ZAIClient struct {
	client         anthropic.Client
	messageService anthropic.MessageService
	model          string
}

// NewZAIClient создает нового клиента z.ai
func NewZAIClient(apiKey string, model string) (*ZAIClient, error) {
	if model == "" {
		model = "glm-4.6" // По умолчанию GLM-4.6
	}

	// z.ai использует Anthropic-совместимый API с кастомным base URL
	// z.ai использует Bearer authentication, поэтому используем WithAuthToken
	client := anthropic.NewClient(
		option.WithAuthToken(apiKey),
		option.WithBaseURL("https://api.z.ai/api/anthropic"),
	)

	return &ZAIClient{
		client:         client,
		messageService: client.Messages,
		model:          model,
	}, nil
}

// GenerateZAIToolDefinitions создает определения инструментов для z.ai API (Anthropic формат)
func GenerateZAIToolDefinitions(toolsList []tools.Tool) []anthropic.ToolUnionParam {
	var toolDefs []anthropic.ToolUnionParam

	for _, tool := range toolsList {
		// Определяем схему параметров
		inputSchema := map[string]interface{}{
			"type":       "object",
			"properties": make(map[string]interface{}),
			"required":   []string{},
		}

		props := inputSchema["properties"].(map[string]interface{})

		switch tool.Name() {
		case "navigate_to_url":
			props["url"] = map[string]interface{}{
				"type":        "string",
				"description": "URL для перехода",
			}
			inputSchema["required"] = []string{"url"}
		case "click_element":
			props["selector"] = map[string]interface{}{
				"type":        "string",
				"description": "CSS селектор элемента для клика",
			}
			inputSchema["required"] = []string{"selector"}
		case "type_text":
			props["selector"] = map[string]interface{}{
				"type":        "string",
				"description": "CSS селектор поля ввода",
			}
			props["text"] = map[string]interface{}{
				"type":        "string",
				"description": "Текст для ввода",
			}
			inputSchema["required"] = []string{"selector", "text"}
		case "take_screenshot":
			props["full_page"] = map[string]interface{}{
				"type":        "boolean",
				"description": "Делать ли скриншот всей страницы",
			}
		case "wait":
			props["seconds"] = map[string]interface{}{
				"type":        "number",
				"description": "Количество секунд для ожидания",
			}
			inputSchema["required"] = []string{"seconds"}
		case "query_dom":
			props["query"] = map[string]interface{}{
				"type":        "string",
				"description": "Описание того, что нужно найти на странице",
			}
			inputSchema["required"] = []string{"query"}
		}

		// Создаем ToolInputSchemaParam
		toolInputSchema := anthropic.ToolInputSchemaParam{
			Type:       "object",
			Properties: inputSchema["properties"],
		}

		// Создаем ToolUnionParam
		toolDef := anthropic.ToolUnionParamOfTool(
			toolInputSchema,
			tool.Name(),
		)

		// Устанавливаем описание, если оно есть
		if desc := tool.Description(); desc != "" {
			if toolDef.OfTool != nil {
				toolDef.OfTool.Description = anthropic.String(desc)
			}
		}

		toolDefs = append(toolDefs, toolDef)
	}

	return toolDefs
}

// ProcessTask обрабатывает задачу и возвращает ответ с возможными вызовами инструментов
// Реализует интерфейс AIClient
func (zc *ZAIClient) ProcessTask(
	ctx context.Context,
	systemPrompt string,
	messages []Message,
	toolDefs interface{},
	toolResults []ToolResult,
) (string, []ToolCall, error) {
	// Конвертируем toolDefs в нужный тип
	var zaiToolDefs []anthropic.ToolUnionParam
	if toolDefsTyped, ok := toolDefs.([]anthropic.ToolUnionParam); ok {
		zaiToolDefs = toolDefsTyped
	}

	// Конвертируем сообщения в формат Anthropic
	var anthropicMessages []anthropic.MessageParam

	// Конвертируем обычные сообщения
	for _, msg := range messages {
		// Пропускаем системные сообщения - они будут переданы отдельно
		if msg.Role == "system" {
			continue
		}

		if msg.Role == "user" {
			anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(
				anthropic.NewTextBlock(msg.Content),
			))
		} else if msg.Role == "assistant" {
			anthropicMessages = append(anthropicMessages, anthropic.NewAssistantMessage(
				anthropic.NewTextBlock(msg.Content),
			))
		}
	}

	// Добавляем результаты инструментов
	for _, result := range toolResults {
		content := result.Content
		if result.IsError {
			content = "Error: " + content
		}

		// Создаем tool result block
		toolResultBlock := anthropic.NewToolResultBlock(
			result.ToolCallID,
			content,
			result.IsError,
		)

		anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(toolResultBlock))
	}

	// Создаем системный промпт
	var systemBlocks []anthropic.TextBlockParam
	if systemPrompt != "" {
		systemBlocks = []anthropic.TextBlockParam{
			{Text: systemPrompt},
		}
	}

	// Создаем запрос
	req := anthropic.MessageNewParams{
		Model:     zc.model,
		MaxTokens: 4096,
		Messages:  anthropicMessages,
		Tools:     zaiToolDefs,
	}
	if len(systemBlocks) > 0 {
		req.System = systemBlocks
	}

	resp, err := zc.messageService.New(ctx, req)
	if err != nil {
		errStr := err.Error()

		// Более понятное сообщение об ошибке аутентификации
		if strings.Contains(errStr, "401") || strings.Contains(errStr, "authentication") || strings.Contains(errStr, "invalid_api_key") {
			return "", nil, fmt.Errorf("ошибка аутентификации: неверный API ключ. Проверьте, что ZAI_API_KEY установлен правильно. Ошибка: %w", err)
		}

		// Ошибка недостаточного баланса
		if strings.Contains(errStr, "insufficient_quota") || strings.Contains(errStr, "billing") || strings.Contains(errStr, "balance") {
			return "", nil, fmt.Errorf("недостаточно баланса на аккаунте z.ai. Перейдите на https://z.ai/manage-apikey/apikey-list для пополнения баланса. Ошибка: %w", err)
		}

		return "", nil, fmt.Errorf("failed to call z.ai API: %w", err)
	}

	// Обрабатываем ответ
	var responseText string
	var toolCalls []ToolCall

	// Обрабатываем Content блоки
	for _, content := range resp.Content {
		// Проверяем тип блока через поле Type
		switch content.Type {
		case "text":
			textBlock := content.AsText()
			if responseText != "" {
				responseText += "\n"
			}
			responseText += textBlock.Text
		case "tool_use":
			toolUseBlock := content.AsToolUse()
			var input map[string]interface{}

			// Парсим аргументы функции из json.RawMessage
			if len(toolUseBlock.Input) > 0 {
				if err := json.Unmarshal(toolUseBlock.Input, &input); err != nil {
					// Если не удалось распарсить, создаем пустой map и логируем ошибку
					log.Printf("⚠️  Предупреждение: не удалось распарсить аргументы инструмента '%s': %v (raw: %s)", toolUseBlock.Name, err, string(toolUseBlock.Input))
					input = map[string]interface{}{"raw": string(toolUseBlock.Input)}
				}
			}

			toolCalls = append(toolCalls, ToolCall{
				ID:    toolUseBlock.ID,
				Name:  toolUseBlock.Name,
				Input: input,
			})
		}
	}

	return responseText, toolCalls, nil
}
