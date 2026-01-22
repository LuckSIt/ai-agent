package agent

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
)

// SecurityLayer проверяет деструктивные действия и запрашивает подтверждение
type SecurityLayer struct {
	enabled bool
}

// NewSecurityLayer создает новый security layer
func NewSecurityLayer(enabled bool) *SecurityLayer {
	return &SecurityLayer{enabled: enabled}
}

// CheckAction проверяет, является ли действие деструктивным и требует подтверждения
func (s *SecurityLayer) CheckAction(toolName string, input map[string]interface{}) (bool, error) {
	if !s.enabled {
		return true, nil // Если security layer отключен, разрешаем все
	}

	// Безопасные инструменты, которые не требуют проверки
	safeTools := []string{
		"query_dom",      // Анализ DOM - безопасно
		"take_screenshot", // Скриншот - безопасно
		"wait",           // Ожидание - безопасно
		"navigate_to_url", // Навигация - обычно безопасна
	}
	for _, safeTool := range safeTools {
		if toolName == safeTool {
			return true, nil // Разрешаем безопасные инструменты без проверки
		}
	}

	// Определяем деструктивные действия
	if s.isDestructiveAction(toolName, input) {
		return s.requestConfirmation(toolName, input)
	}

	return true, nil
}

// isDestructiveAction определяет, является ли действие деструктивным
func (s *SecurityLayer) isDestructiveAction(toolName string, input map[string]interface{}) bool {
	// Ключевые слова, указывающие на деструктивные действия
	// Исключаем слова, которые могут быть в запросах query_dom
	destructiveKeywords := []string{
		"оплат", "купи", "заказ", "покупк", "payment", "buy", "order", "purchase",
		"удал", "delete", "remove", "удали",
		"отправ", "submit", "подтверд", "confirm",
		"отмен", "cancel", "аннул",
	}
	
	// Не проверяем query_dom - это безопасный инструмент
	if toolName == "query_dom" {
		return false
	}

	// Проверяем параметры инструмента
	for _, value := range input {
		if str, ok := value.(string); ok {
			lowerStr := strings.ToLower(str)
			for _, keyword := range destructiveKeywords {
				if strings.Contains(lowerStr, keyword) {
					return true
				}
			}
		}
	}

	// Проверяем селекторы, которые могут указывать на деструктивные действия
	if selector, ok := input["selector"].(string); ok {
		lowerSelector := strings.ToLower(selector)
		destructiveSelectors := []string{
			"buy", "purchase", "order", "pay", "submit", "confirm",
			"delete", "remove", "cancel",
		}
		for _, ds := range destructiveSelectors {
			if strings.Contains(lowerSelector, ds) {
				return true
			}
		}
	}

	return false
}

// requestConfirmation запрашивает подтверждение у пользователя
func (s *SecurityLayer) requestConfirmation(toolName string, input map[string]interface{}) (bool, error) {
	fmt.Println("\n⚠️  ВНИМАНИЕ: Обнаружено потенциально деструктивное действие!")
	fmt.Printf("   Инструмент: %s\n", toolName)
	fmt.Printf("   Параметры: %v\n", input)
	fmt.Print("\n   Продолжить? (yes/no): ")

	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return false, fmt.Errorf("failed to read user input")
	}

	response := strings.TrimSpace(strings.ToLower(scanner.Text()))
	if response == "yes" || response == "y" || response == "да" {
		log.Println("✅ Пользователь подтвердил действие")
		return true, nil
	}

	log.Println("❌ Пользователь отклонил действие")
	return false, nil
}
