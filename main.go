package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"ai-agent/internal/agent"
	"ai-agent/internal/browser"
)

func main() {
	// Подавляем ERROR логи от chromedp (они не критичны и засоряют вывод)
	// Создаем фильтр, который игнорирует ERROR сообщения от chromedp
	originalLogOutput := log.Writer()
	log.SetOutput(&logFilter{writer: originalLogOutput})
	
	// Определяем провайдера и API ключ
	var provider agent.ProviderType
	var apiKey string
	var model string

	// Проверяем z.ai API ключ
	zaiKey := os.Getenv("ZAI_API_KEY")

	if zaiKey != "" {
		provider = agent.ProviderZAI
		apiKey = zaiKey
		model = "glm-4.6" // Модель z.ai по умолчанию
		
		fmt.Println("✅ Используется z.ai (GLM-4.6)")
	} else {
		fmt.Println("❌ ОШИБКА: Не установлен API ключ!")
		fmt.Println()
		fmt.Println("Установите z.ai API ключ:")
		fmt.Println()
		fmt.Println("PowerShell:")
		fmt.Println("   $env:ZAI_API_KEY=\"ваш_ключ_zai\"")
		fmt.Println()
		fmt.Println("Постоянно:")
		fmt.Println("   [System.Environment]::SetEnvironmentVariable(\"ZAI_API_KEY\", \"ваш_ключ_zai\", \"User\")")
		fmt.Println()
		fmt.Println("Получить ключ и пополнить баланс: https://z.ai/manage-apikey/apikey-list")
		fmt.Println()
		os.Exit(1)
	}

	// Конфигурация браузера
	// Используем временную директорию для избежания проблем с поврежденными данными
	browserCfg := browser.Config{
		Headless:    false, // Видимый браузер
		UserDataDir: "",    // Используем временную директорию (не сохраняем данные между запусками)
		WindowSize: browser.WindowSize{
			Width:  1280,
			Height: 720,
		},
		Timeout: 0, // Без таймаута
	}

	// Конфигурация агента
	agentCfg := agent.Config{
		Provider:      provider,
		APIKey:        apiKey,
		Model:         model,
		BrowserConfig: browserCfg,
		MaxIterations: 50,
	}

	// Создаем агента
	ag, err := agent.NewAgent(agentCfg)
	if err != nil {
		log.Fatalf("❌ Не удалось создать агента: %v", err)
	}
	defer ag.Close()

	// Обработка сигналов для корректного завершения
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\n\n⚠️  Получен сигнал завершения. Закрываю браузер...")
		ag.Close()
		os.Exit(0)
	}()

	fmt.Println("🤖 AI Agent для автоматизации браузера")
	fmt.Println("======================================")
	fmt.Println()
	fmt.Println("Агент готов к работе. Введите задачу для выполнения.")
	fmt.Println("Пример: 'Открой google.com и найди информацию о Go программировании'")
	fmt.Println("Для выхода введите 'exit' или 'quit'")
	fmt.Println()

	// Создаем контекст
	ctx := context.Background()

	// Интерактивный режим
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("\nВы: ")
		if !scanner.Scan() {
			break
		}

		task := strings.TrimSpace(scanner.Text())
		if task == "" {
			continue
		}

		if task == "exit" || task == "quit" {
			fmt.Println("👋 До свидания!")
			break
		}

		// Выполняем задачу
		fmt.Println()
		err := ag.ExecuteTask(ctx, task)
		if err != nil {
			log.Printf("❌ Ошибка выполнения задачи: %v\n", err)
		}

		fmt.Println("\n" + strings.Repeat("-", 50))
		fmt.Println("Готов к следующей задаче.")
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Ошибка чтения ввода: %v", err)
	}
}

// min возвращает минимум из двух чисел
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// logFilter фильтрует ERROR сообщения от chromedp
type logFilter struct {
	writer io.Writer
}

func (lf *logFilter) Write(p []byte) (n int, err error) {
	// Подавляем ERROR сообщения от chromedp
	msg := string(p)
	if strings.Contains(msg, "ERROR: could not unmarshal event") ||
		strings.Contains(msg, "unknown PrivateNetworkRequestPolicy") ||
		strings.Contains(msg, "unknown ClientNavigationReason") ||
		strings.Contains(msg, "parse error: expected string near offset") {
		// Игнорируем эти сообщения
		return len(p), nil
	}
	// Пропускаем все остальные логи
	return lf.writer.Write(p)
}
