package agent

import (
	"context"
	"fmt"
	"log"
	"strings"

	"ai-agent/internal/browser"
	ctxmgr "ai-agent/internal/context"
	"ai-agent/internal/tools"
)

// Agent основной агент для автономного выполнения задач
type Agent struct {
	aiClient           AIClient
	browser            *browser.Browser
	tools              []tools.Tool
	contextMgr         *ctxmgr.Manager
	systemPrompt       string
	maxIterations      int
	securityLayer      *SecurityLayer
	conversationHistory []Message // история диалога между вызовами ExecuteTask
	maxHistoryMessages int        // максимум сообщений в истории (0 = не хранить)
}

// Config конфигурация агента
type Config struct {
	Provider      ProviderType // Тип провайдера (zai)
	APIKey        string       // API ключ для выбранного провайдера
	Model         string       // Название модели
	BrowserConfig browser.Config
	MaxIterations int
}

// NewAgent создает новый экземпляр агента
func NewAgent(cfg Config) (*Agent, error) {
	// Определяем провайдера по умолчанию, если не указан
	if cfg.Provider == "" {
		cfg.Provider = ProviderZAI // По умолчанию z.ai
	}

	// Создаем AI клиент в зависимости от провайдера
	aiClient, err := NewAIClient(cfg.Provider, cfg.APIKey, cfg.Model)
	if err != nil {
		return nil, fmt.Errorf("failed to create AI client: %w", err)
	}

	// Создаем браузер
	br, err := browser.New(cfg.BrowserConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create browser: %w", err)
	}

	// Создаем инструменты
	toolsList := tools.GetTools(br)

	// Создаем context manager
	contextMgr := ctxmgr.NewManager(10000) // 10k символов по умолчанию

	// Системный промпт для агента
	systemPrompt := buildSystemPrompt()

	maxIterations := cfg.MaxIterations
	if maxIterations <= 0 {
		maxIterations = 50 // По умолчанию максимум 50 итераций
	}

	// Создаем security layer
	securityLayer := NewSecurityLayer(true) // По умолчанию включен

	return &Agent{
		aiClient:            aiClient,
		browser:             br,
		tools:               toolsList,
		contextMgr:          contextMgr,
		systemPrompt:        systemPrompt,
		maxIterations:       maxIterations,
		securityLayer:       securityLayer,
		conversationHistory: nil,
		maxHistoryMessages:  30, // храним последние ~15 пар user/assistant для контекста
	}, nil
}

// ExecuteTask выполняет задачу автономно
func (a *Agent) ExecuteTask(ctx context.Context, task string) error {
	log.Printf("🚀 Начинаю выполнение задачи: %s\n", task)

	// Инициализируем историю: недавний контекст диалога + новая задача
	messages := a.getRecentHistory()
	messages = append(messages, Message{Role: "user", Content: task})

	// Генерируем определения инструментов для z.ai
	toolDefs := GenerateZAIToolDefinitions(a.tools)

	// Создаем map инструментов для быстрого доступа
	toolMap := make(map[string]tools.Tool)
	for _, tool := range a.tools {
		toolMap[tool.Name()] = tool
	}

	// Основной цикл выполнения задачи
	for iteration := 0; iteration < a.maxIterations; iteration++ {
		log.Printf("\n📊 Итерация %d/%d\n", iteration+1, a.maxIterations)

		// Получаем текущую информацию о странице для контекста
		pageContext := a.getCurrentPageContext()

		// Добавляем контекст страницы в сообщения, если есть
		var messagesWithContext []Message
		messagesWithContext = append(messagesWithContext, messages...)
		if pageContext != "" {
			messagesWithContext = append(messagesWithContext, Message{
				Role:    "system",
				Content: "Текущее состояние страницы:\n" + pageContext,
			})
		}

		// Обрабатываем задачу через AI
		// Для z.ai передаем toolDefs как []anthropic.Tool
		toolDefsInterface := toolDefs

		responseText, toolCalls, err := a.aiClient.ProcessTask(
			ctx,
			a.systemPrompt,
			messagesWithContext,
			toolDefsInterface,
			[]ToolResult{}, // Результаты инструментов из предыдущей итерации уже в messages
		)
		if err != nil {
			return fmt.Errorf("failed to process task: %w", err)
		}

		// Выводим ответ агента
		if responseText != "" {
			log.Printf("🤖 Агент: %s\n", responseText)
			messages = append(messages, Message{
				Role:    "assistant",
				Content: responseText,
			})
		}

		// Если нет вызовов инструментов, задача завершена
		if len(toolCalls) == 0 {
			log.Println("✅ Задача выполнена!")
			a.appendToHistory(messages)
			return nil
		}

		// Выполняем инструменты
		var toolResults []ToolResult
		for _, toolCall := range toolCalls {
			log.Printf("🔧 Вызываю инструмент: %s\n", toolCall.Name)
			log.Printf("   Параметры: %v\n", toolCall.Input)

			// Проверяем через security layer
			allowed, err := a.securityLayer.CheckAction(toolCall.Name, toolCall.Input)
			if err != nil {
				log.Printf("❌ Ошибка проверки безопасности: %v\n", err)
				toolResults = append(toolResults, ToolResult{
					ToolCallID: toolCall.ID,
					Content:    fmt.Sprintf("Security check failed: %v", err),
					IsError:    true,
				})
				continue
			}

			if !allowed {
				log.Printf("🚫 Действие отклонено пользователем\n")
				toolResults = append(toolResults, ToolResult{
					ToolCallID: toolCall.ID,
					Content:    "Действие было отклонено пользователем из соображений безопасности",
					IsError:    true,
				})
				continue
			}

			tool, exists := toolMap[toolCall.Name]
			if !exists {
				result := ToolResult{
					ToolCallID: toolCall.ID,
					Content:    fmt.Sprintf("Инструмент '%s' не найден", toolCall.Name),
					IsError:    true,
				}
				toolResults = append(toolResults, result)
				continue
			}

			// Выполняем инструмент с обработкой ошибок
			result, err := a.executeToolWithRetry(ctx, tool, toolCall)
			if err != nil {
				log.Printf("❌ Ошибка выполнения инструмента: %v\n", err)
				toolResults = append(toolResults, ToolResult{
					ToolCallID: toolCall.ID,
					Content:    err.Error(),
					IsError:    true,
				})
			} else {
				resultStr := fmt.Sprintf("%v", result)
				log.Printf("✅ Результат: %s\n", resultStr)
				toolResults = append(toolResults, ToolResult{
					ToolCallID: toolCall.ID,
					Content:    resultStr,
					IsError:    false,
				})
			}
		}

		// Добавляем результаты инструментов в историю
		// (они будут добавлены в следующей итерации через ProcessTask)
		for _, result := range toolResults {
			content := result.Content
			if result.IsError {
				content = "Error: " + content
			}
			messages = append(messages, Message{
				Role:    "user",
				Content: fmt.Sprintf("Tool result (ID: %s): %s", result.ToolCallID, content),
			})
		}
	}

	return fmt.Errorf("достигнут максимум итераций (%d)", a.maxIterations)
}

// getCurrentPageContext получает текущий контекст страницы
func (a *Agent) getCurrentPageContext() string {
	html, err := a.browser.GetHTML()
	if err != nil {
		return ""
	}

	// Получаем текущий URL
	var url string
	if err := a.browser.Evaluate("window.location.href", &url); err != nil {
		url = "" // Если не удалось получить URL, используем пустую строку
	}

	// Извлекаем информацию о странице
	pageInfo, err := a.contextMgr.ExtractPageInfo(html, url)
	if err != nil {
		return ""
	}

	// Форматируем для отправки в AI
	return a.contextMgr.FormatPageInfo(pageInfo)
}

// getRecentHistory возвращает последние сообщения из истории диалога для контекста
func (a *Agent) getRecentHistory() []Message {
	if a.maxHistoryMessages <= 0 || len(a.conversationHistory) == 0 {
		return nil
	}
	n := len(a.conversationHistory)
	if n > a.maxHistoryMessages {
		return append([]Message(nil), a.conversationHistory[n-a.maxHistoryMessages:]...)
	}
	return append([]Message(nil), a.conversationHistory...)
}

// appendToHistory добавляет текущий обмен сообщениями в историю и обрезает при превышении лимита
func (a *Agent) appendToHistory(messages []Message) {
	if a.maxHistoryMessages <= 0 || len(messages) == 0 {
		return
	}
	a.conversationHistory = append(a.conversationHistory, messages...)
	for len(a.conversationHistory) > a.maxHistoryMessages {
		a.conversationHistory = a.conversationHistory[1:]
	}
}

// Close закрывает агента и освобождает ресурсы
func (a *Agent) Close() error {
	if a.browser != nil {
		return a.browser.Close()
	}
	return nil
}

// buildSystemPrompt создает системный промпт для агента
func buildSystemPrompt() string {
	return `Ты автономный AI-агент, который управляет веб-браузером для выполнения сложных многошаговых задач.

Твои возможности:
- Навигация по веб-страницам
- Взаимодействие с элементами (клики, ввод текста)
- Анализ содержимого страниц через query_dom
- Выполнение многошаговых задач

Важные принципы:
1. Работай автономно - принимай решения самостоятельно на основе текущего состояния страницы
2. Анализируй страницу перед действиями - используй query_dom для понимания структуры страницы
3. Будь точным - используй правильные селекторы для элементов
4. Обрабатывай ошибки - если действие не удалось, попробуй другой подход
5. Сообщай о прогрессе - объясняй, что делаешь и почему
6. Контекст диалога: тебе передаётся история предыдущих сообщений. Если пользователь говорит «подай отклик с этим письмом», «сделай это», «да, подай» — используй контекст: на какой странице ты был, какое сопроводительное письмо составил, на какую вакансию откликаться. Не проси повторно ссылку или текст письма — действуй по контексту и текущей странице в браузере.

КРИТИЧЕСКИ ВАЖНО:
- ЗАПРЕЩЕНО использовать take_screenshot без явного запроса пользователя! Скриншоты создают файлы и замедляют работу.
- Для анализа страницы ВСЕГДА используй query_dom, НИКОГДА не делай скриншоты для анализа.
- Если ты попытаешься сделать скриншот без запроса пользователя - это ошибка!
- НИКОГДА не используй скриншоты для изучения резюме или вакансий - используй query_dom с правильными запросами!

Работа с сайтами:
- ВСЕГДА используй клики по элементам и взаимодействие с интерфейсом, а не прямые URL (кроме первоначальной навигации на сайт)
- Если селектор находит много элементов (ошибка "matched node X"), попробуй более специфичный селектор или используй другой подход
- НЕ используй невалидные CSS селекторы типа :has(:contains()) - используй только стандартные CSS селекторы
- При поиске элементов обращай внимание на пометки "(видим)" и "(скрыт)" в результатах query_dom - используй только видимые элементы

Помни: ты должен сам определять, какие действия нужны для выполнения задачи. Не используй заготовки или предопределенные планы. Анализируй страницу через query_dom, находи нужные элементы, используй их селекторы для взаимодействия. Думай самостоятельно на каждом шаге.`
}

// PrintToolCalls выводит информацию о вызовах инструментов (для отладки)
func (a *Agent) PrintToolCalls(toolCalls []ToolCall) {
	if len(toolCalls) == 0 {
		return
	}

	fmt.Println("\n📋 Вызовы инструментов:")
	for _, tc := range toolCalls {
		fmt.Printf("  - %s (ID: %s)\n", tc.Name, tc.ID)
		for key, value := range tc.Input {
			fmt.Printf("    %s: %v\n", key, value)
		}
	}
	fmt.Println()
}

// executeToolWithRetry выполняет инструмент с повторными попытками при ошибках
func (a *Agent) executeToolWithRetry(ctx context.Context, tool tools.Tool, toolCall ToolCall) (interface{}, error) {
	maxRetries := 2
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("   🔄 Повторная попытка %d/%d\n", attempt, maxRetries)
		}

		result, err := tool.Execute(ctx, a.browser.Context(), toolCall.Input)
		if err == nil {
			return result, nil
		}

		lastErr = err

		// Анализируем ошибку и решаем, стоит ли повторять
		errStr := err.Error()
		// Если ошибка связана с тем, что элемент не найден, не найден уникально, или не видим, не повторяем
		// Также не повторяем при ошибках парсинга селектора (невалидные CSS селекторы)
		// И не повторяем при ошибках контекста или пустых селекторах
		if strings.Contains(errStr, "not found") ||
			strings.Contains(errStr, "not visible") ||
			strings.Contains(errStr, "matched node") ||
			strings.Contains(errStr, "multiple nodes") ||
			strings.Contains(errStr, "invalid selector") ||
			strings.Contains(errStr, "parse error") ||
			strings.Contains(errStr, ":contains") ||
			strings.Contains(errStr, ":has(") ||
			strings.Contains(errStr, "invalid context") ||
			strings.Contains(errStr, "context canceled") ||
			strings.Contains(errStr, "context deadline exceeded") ||
			strings.Contains(errStr, "selector cannot be empty") ||
			strings.Contains(errStr, "selector ''") {
			break
		}
	}

	return nil, fmt.Errorf("failed after %d attempts: %w", maxRetries+1, lastErr)
}
