package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// Tool представляет инструмент для взаимодействия с браузером
type Tool interface {
	Name() string
	Description() string
	Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error)
}

// BrowserContext предоставляет доступ к браузеру для инструментов
type BrowserContext interface {
	Run(actions ...chromedp.Action) error
	Navigate(url string) error
	WaitVisible(selector string) error
	Screenshot(filename string) error
	GetHTML() (string, error)
	Evaluate(expression string, result interface{}) error
}

// NavigateTool инструмент для навигации по URL
type NavigateTool struct {
	browser BrowserContext
}

func NewNavigateTool(browser BrowserContext) *NavigateTool {
	return &NavigateTool{browser: browser}
}

func (t *NavigateTool) Name() string {
	return "navigate_to_url"
}

func (t *NavigateTool) Description() string {
	return "Переходит на указанный URL. Принимает параметр 'url' (string) - адрес для перехода."
}

func (t *NavigateTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	url, ok := args["url"].(string)
	if !ok {
		return nil, fmt.Errorf("parameter 'url' is required and must be a string")
	}

	if err := t.browser.Navigate(url); err != nil {
		return nil, fmt.Errorf("failed to navigate to %s: %w", url, err)
	}

	// Небольшая задержка для полной загрузки динамического контента
	time.Sleep(500 * time.Millisecond)

	return fmt.Sprintf("Successfully navigated to %s", url), nil
}

// ClickTool инструмент для клика по элементу
type ClickTool struct {
	browser BrowserContext
}

func NewClickTool(browser BrowserContext) *ClickTool {
	return &ClickTool{browser: browser}
}

func (t *ClickTool) Name() string {
	return "click_element"
}

func (t *ClickTool) Description() string {
	return "Кликает по элементу на странице. Принимает параметр 'selector' (string) - CSS селектор элемента."
}

func (t *ClickTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	selector, ok := args["selector"].(string)
	if !ok {
		return nil, fmt.Errorf("parameter 'selector' is required and must be a string")
	}
	
	// Проверяем, что селектор не пустой
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil, fmt.Errorf("selector cannot be empty")
	}

	// Сначала проверяем существование элемента через JavaScript с таймаутом
	// Это быстрее и надежнее, чем WaitVisible, который может зависать
	checkCode := fmt.Sprintf(`
		(function() {
			var element = document.querySelector('%s');
			if (!element) {
				return { found: false, visible: false };
			}
			var rect = element.getBoundingClientRect();
			var style = window.getComputedStyle(element);
			var visible = rect.width > 0 && rect.height > 0 && 
				style.display !== 'none' && 
				style.visibility !== 'hidden' && 
				style.opacity !== '0';
			return { found: true, visible: visible };
		})();
	`, selector)

	type ElementCheck struct {
		Found   bool `json:"found"`
		Visible bool `json:"visible"`
	}
	var check ElementCheck
	
	// Проверяем элемент через JavaScript
	if err := t.browser.Evaluate(checkCode, &check); err != nil {
		// Если проверка не удалась, пробуем WaitVisible с таймаутом
		waitCtx, waitCancel := context.WithTimeout(ctx, 5*time.Second)
		defer waitCancel()
		
		if waitErr := chromedp.Run(waitCtx, chromedp.WaitVisible(selector)); waitErr != nil {
			return nil, fmt.Errorf("element with selector '%s' not found or not visible: %w", selector, waitErr)
		}
	} else {
		if !check.Found {
			return nil, fmt.Errorf("element with selector '%s' not found on page", selector)
		}
		if !check.Visible {
			return nil, fmt.Errorf("element with selector '%s' found but not visible", selector)
		}
	}

	// Используем JavaScript для клика (более надежно)
	jsCode := fmt.Sprintf(`
		(function() {
			var element = document.querySelector('%s');
			if (!element) {
				throw new Error('Element not found with selector: %s');
			}
			// Прокручиваем элемент в видимую область
			element.scrollIntoView({ behavior: 'auto', block: 'center' });
			// Небольшая задержка для прокрутки
			var start = Date.now();
			while (Date.now() - start < 100) {}
			// Создаем и диспатчим клик событие
			var clickEvent = new MouseEvent('click', {
				view: window,
				bubbles: true,
				cancelable: true,
				button: 0
			});
			element.dispatchEvent(clickEvent);
			// Также пробуем нативный клик (это более надежно)
			if (typeof element.click === 'function') {
				element.click();
			}
			return true;
		})();
	`, selector, selector)
	
	var jsResult bool
	if jsErr := t.browser.Evaluate(jsCode, &jsResult); jsErr != nil {
		// Если JavaScript не сработал, пробуем chromedp с таймаутом
		clickCtx, clickCancel := context.WithTimeout(ctx, 5*time.Second)
		defer clickCancel()
		
		if err := chromedp.Run(clickCtx, chromedp.Click(selector)); err != nil {
			return nil, fmt.Errorf("failed to click element '%s' (both JS and chromedp failed): JS error: %v, chromedp error: %v", selector, jsErr, err)
		}
	}

	// Небольшая задержка после клика для обработки
	time.Sleep(500 * time.Millisecond)

	return fmt.Sprintf("Successfully clicked element with selector '%s'", selector), nil
}

// TypeTextTool инструмент для ввода текста
type TypeTextTool struct {
	browser BrowserContext
}

func NewTypeTextTool(browser BrowserContext) *TypeTextTool {
	return &TypeTextTool{browser: browser}
}

func (t *TypeTextTool) Name() string {
	return "type_text"
}

func (t *TypeTextTool) Description() string {
	return "Вводит текст в поле ввода. Принимает параметры: 'selector' (string) - CSS селектор поля, 'text' (string) - текст для ввода."
}

func (t *TypeTextTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	selector, ok := args["selector"].(string)
	if !ok {
		return nil, fmt.Errorf("parameter 'selector' is required and must be a string")
	}
	
	// Проверяем, что селектор не пустой
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil, fmt.Errorf("selector cannot be empty")
	}

	text, ok := args["text"].(string)
	if !ok {
		return nil, fmt.Errorf("parameter 'text' is required and must be a string")
	}

	// Проверяем существование элемента через JavaScript с таймаутом
	checkCode := fmt.Sprintf(`
		(function() {
			var element = document.querySelector('%s');
			if (!element) {
				return { found: false, visible: false };
			}
			var rect = element.getBoundingClientRect();
			var style = window.getComputedStyle(element);
			var visible = rect.width > 0 && rect.height > 0 && 
				style.display !== 'none' && 
				style.visibility !== 'hidden' && 
				style.opacity !== '0';
			return { found: true, visible: visible };
		})();
	`, selector)

	type ElementCheck struct {
		Found   bool `json:"found"`
		Visible bool `json:"visible"`
	}
	var check ElementCheck
	
	// Проверяем элемент через JavaScript
	if err := t.browser.Evaluate(checkCode, &check); err != nil {
		// Если проверка не удалась, пробуем WaitVisible с таймаутом
		waitCtx, waitCancel := context.WithTimeout(ctx, 5*time.Second)
		defer waitCancel()
		
		if waitErr := chromedp.Run(waitCtx, chromedp.WaitVisible(selector)); waitErr != nil {
			return nil, fmt.Errorf("element with selector '%s' not found or not visible: %w", selector, waitErr)
		}
	} else {
		if !check.Found {
			return nil, fmt.Errorf("element with selector '%s' not found on page", selector)
		}
		if !check.Visible {
			return nil, fmt.Errorf("element with selector '%s' found but not visible", selector)
		}
	}

	// Используем JavaScript для более надежного ввода текста
	// Это работает лучше, чем chromedp.SendKeys, особенно когда селектор находит много элементов
	jsCode := fmt.Sprintf(`
		(function() {
			var element = document.querySelector('%s');
			if (!element) {
				throw new Error('Element not found');
			}
			element.focus();
			element.value = '';
			element.value = %s;
			// Триггерим события для обновления состояния
			element.dispatchEvent(new Event('input', { bubbles: true }));
			element.dispatchEvent(new Event('change', { bubbles: true }));
			return true;
		})();
	`, selector, fmt.Sprintf("%q", text))

	var result bool
	if err := t.browser.Evaluate(jsCode, &result); err != nil {
		// Если JavaScript не сработал, пробуем стандартный способ
		if err := t.browser.Run(
			chromedp.Focus(selector),
			chromedp.Clear(selector),
			chromedp.SendKeys(selector, text),
		); err != nil {
			return nil, fmt.Errorf("failed to type text into element '%s': %w", selector, err)
		}
	}

	// Небольшая задержка после ввода
	time.Sleep(300 * time.Millisecond)

	return fmt.Sprintf("Successfully typed text into element with selector '%s'", selector), nil
}

// ScreenshotTool инструмент для создания скриншота
type ScreenshotTool struct {
	browser BrowserContext
}

func NewScreenshotTool(browser BrowserContext) *ScreenshotTool {
	return &ScreenshotTool{browser: browser}
}

func (t *ScreenshotTool) Name() string {
	return "take_screenshot"
}

func (t *ScreenshotTool) Description() string {
	return "Делает скриншот текущей страницы. Принимает опциональный параметр 'full_page' (bool) - делать ли скриншот всей страницы (по умолчанию false)."
}

func (t *ScreenshotTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	// fullPage параметр пока не используется, но оставляем для будущей реализации
	_ = args["full_page"]

	timestamp := time.Now().UnixNano() / int64(time.Millisecond)
	filename := fmt.Sprintf("screenshot-%d.png", timestamp)

	if err := t.browser.Screenshot(filename); err != nil {
		return nil, fmt.Errorf("failed to take screenshot: %w", err)
	}

	return fmt.Sprintf("Screenshot saved as %s", filename), nil
}

// WaitTool инструмент для ожидания
type WaitTool struct {
	browser BrowserContext
}

func NewWaitTool(browser BrowserContext) *WaitTool {
	return &WaitTool{browser: browser}
}

func (t *WaitTool) Name() string {
	return "wait"
}

func (t *WaitTool) Description() string {
	return "Ждет указанное количество секунд. Принимает параметр 'seconds' (number) - количество секунд для ожидания."
}

func (t *WaitTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	seconds, ok := args["seconds"].(float64)
	if !ok {
		return nil, fmt.Errorf("parameter 'seconds' is required and must be a number")
	}

	duration := time.Duration(seconds) * time.Second
	time.Sleep(duration)

	return fmt.Sprintf("Waited for %.1f seconds", seconds), nil
}

// QueryDOMTool инструмент для запроса DOM с использованием sub-agent
type QueryDOMTool struct {
	browser   BrowserContext
	subAgent  *DOMSubAgent
}

func NewQueryDOMTool(browser BrowserContext) *QueryDOMTool {
	return &QueryDOMTool{
		browser:  browser,
		subAgent: NewDOMSubAgent(browser),
	}
}

func (t *QueryDOMTool) Name() string {
	return "query_dom"
}

func (t *QueryDOMTool) Description() string {
	return "Запрашивает информацию о DOM элементах на странице. Принимает параметр 'query' (string) - описание того, что нужно найти на странице (например: 'найди кнопки', 'покажи поля ввода', 'есть ли форма')."
}

func (t *QueryDOMTool) Execute(ctx context.Context, browserCtx context.Context, args map[string]interface{}) (interface{}, error) {
	query, ok := args["query"].(string)
	if !ok {
		return nil, fmt.Errorf("parameter 'query' is required and must be a string")
	}

	// Используем sub-agent для анализа DOM
	result, err := t.subAgent.QueryDOM(query)
	if err != nil {
		return nil, fmt.Errorf("DOM Sub-agent: Processing query... Failed: %w", err)
	}

	return fmt.Sprintf("DOM Sub-agent: Processing query...\n%s", result), nil
}

// GetTools возвращает список всех доступных инструментов
func GetTools(browser BrowserContext) []Tool {
	return []Tool{
		NewNavigateTool(browser),
		NewClickTool(browser),
		NewTypeTextTool(browser),
		NewScreenshotTool(browser),
		NewWaitTool(browser),
		NewQueryDOMTool(browser),
	}
}
