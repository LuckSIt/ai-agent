package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"
)

// Browser представляет обертку над chromedp для управления браузером
type Browser struct {
	ctx    context.Context
	cancel context.CancelFunc
	opts   []chromedp.ContextOption
}

// Config содержит конфигурацию браузера
type Config struct {
	Headless       bool
	UserDataDir    string // Путь для persistent sessions
	WindowSize     WindowSize
	Timeout        time.Duration
	RemoteDebugURL string // Если нужно подключиться к существующему браузеру
}

// WindowSize определяет размер окна браузера
type WindowSize struct {
	Width  int
	Height int
}

// New создает новый экземпляр Browser
func New(cfg Config) (*Browser, error) {
	var allocCtx context.Context
	var cancel context.CancelFunc

	// Если указан remote debug URL, подключаемся к существующему браузеру
	if cfg.RemoteDebugURL != "" {
		allocCtx, cancel = chromedp.NewRemoteAllocator(context.Background(), cfg.RemoteDebugURL)
	} else {
		// Создаем новый браузер
		allocOpts := append(chromedp.DefaultExecAllocatorOptions[:],
			chromedp.NoFirstRun,
			chromedp.NoDefaultBrowserCheck,
			chromedp.DisableGPU,
			chromedp.NoSandbox, // Отключаем sandbox для стабильности
		)

		// Настройка user data dir для persistent sessions
		if cfg.UserDataDir != "" {
			// Создаем директорию, если её нет
			if err := os.MkdirAll(cfg.UserDataDir, 0755); err != nil {
				return nil, fmt.Errorf("failed to create user data dir: %w", err)
			}
			allocOpts = append(allocOpts, chromedp.UserDataDir(cfg.UserDataDir))
		}

		// Настройка размера окна
		if cfg.WindowSize.Width > 0 && cfg.WindowSize.Height > 0 {
			allocOpts = append(allocOpts, chromedp.WindowSize(cfg.WindowSize.Width, cfg.WindowSize.Height))
		}

		// Если не headless, убираем флаг headless
		if !cfg.Headless {
			allocOpts = append(allocOpts, chromedp.Flag("headless", false))
		}

		allocCtx, cancel = chromedp.NewExecAllocator(context.Background(), allocOpts...)
	}

	ctx, cancel2 := chromedp.NewContext(allocCtx)
	if cfg.Timeout > 0 {
		ctx, cancel2 = context.WithTimeout(ctx, cfg.Timeout)
	}

	// Объединяем cancel функции
	finalCancel := func() {
		cancel2()
		cancel()
	}

	b := &Browser{
		ctx:    ctx,
		cancel: finalCancel,
		opts:   nil,
	}

	// Ждем инициализации браузера перед возвратом
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		finalCancel()
		return nil, fmt.Errorf("failed to initialize browser: %w", err)
	}

	return b, nil
}

// Context возвращает контекст браузера
func (b *Browser) Context() context.Context {
	return b.ctx
}

// Run выполняет действия в браузере
func (b *Browser) Run(actions ...chromedp.Action) error {
	return chromedp.Run(b.ctx, actions...)
}

// Navigate переходит на указанный URL
func (b *Browser) Navigate(url string) error {
	// Навигация с ожиданием загрузки страницы
	return chromedp.Run(b.ctx,
		chromedp.Navigate(url),
		chromedp.WaitVisible("body", chromedp.ByQuery),
	)
}

// WaitVisible ждет появления элемента
func (b *Browser) WaitVisible(selector string) error {
	return chromedp.Run(b.ctx, chromedp.WaitVisible(selector))
}

// Screenshot делает скриншот страницы
func (b *Browser) Screenshot(filename string) error {
	var buf []byte
	if err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot(&buf)); err != nil {
		return fmt.Errorf("failed to capture screenshot: %w", err)
	}

	if err := os.WriteFile(filename, buf, 0644); err != nil {
		return fmt.Errorf("failed to save screenshot: %w", err)
	}

	return nil
}

// GetHTML возвращает HTML содержимое страницы
func (b *Browser) GetHTML() (string, error) {
	var html string
	err := chromedp.Run(b.ctx, chromedp.OuterHTML("html", &html))
	return html, err
}

// Evaluate выполняет JavaScript и возвращает результат
func (b *Browser) Evaluate(expression string, result interface{}) error {
	return chromedp.Run(b.ctx, chromedp.Evaluate(expression, result))
}

// Close закрывает браузер
func (b *Browser) Close() error {
	if b.cancel != nil {
		b.cancel()
	}
	return nil
}

// GetDefaultUserDataDir возвращает путь к директории по умолчанию для user data
func GetDefaultUserDataDir() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "browser-data")
	}
	return filepath.Join(homeDir, ".ai-agent-browser")
}
