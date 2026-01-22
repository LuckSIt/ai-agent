package context

import (
	"fmt"
	"strings"
)

// Manager управляет контекстом для AI, извлекая релевантную информацию со страниц
// без отправки полного HTML в контекст
type Manager struct {
	maxContextLength int
}

// NewManager создает новый Context Manager
func NewManager(maxContextLength int) *Manager {
	if maxContextLength <= 0 {
		maxContextLength = 10000 // По умолчанию 10k символов
	}
	return &Manager{
		maxContextLength: maxContextLength,
	}
}

// PageInfo содержит извлеченную информацию о странице
type PageInfo struct {
	Title       string
	URL         string
	MainContent string // Основной контент страницы
	InteractiveElements []InteractiveElement
	Links       []Link
	Forms       []Form
}

// InteractiveElement описывает интерактивный элемент на странице
type InteractiveElement struct {
	Type        string // button, input, link, etc.
	Selector    string
	Text        string
	Placeholder string
	Visible     bool
}

// Link описывает ссылку на странице
type Link struct {
	Text    string
	Href    string
	Visible bool
}

// Form описывает форму на странице
type Form struct {
	Action      string
	Method      string
	Inputs      []FormInput
	SubmitButton string
}

// FormInput описывает поле ввода в форме
type FormInput struct {
	Type        string
	Name        string
	Placeholder string
	Value       string
}

// ExtractPageInfo извлекает релевантную информацию из HTML
// без отправки всего HTML в контекст
func (m *Manager) ExtractPageInfo(html, url string) (*PageInfo, error) {
	info := &PageInfo{
		URL:         url,
		InteractiveElements: []InteractiveElement{},
		Links:       []Link{},
		Forms:       []Form{},
	}

	// Извлекаем заголовок
	info.Title = extractTitle(html)

	// Извлекаем основной контент (упрощенная версия)
	info.MainContent = extractMainContent(html, m.maxContextLength)

	// Извлекаем интерактивные элементы
	info.InteractiveElements = extractInteractiveElements(html)

	// Извлекаем ссылки
	info.Links = extractLinks(html)

	// Извлекаем формы
	info.Forms = extractForms(html)

	return info, nil
}

// FormatPageInfo форматирует информацию о странице для отправки в AI
func (m *Manager) FormatPageInfo(info *PageInfo) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("**Страница:** %s", info.URL))
	parts = append(parts, fmt.Sprintf("**Заголовок:** %s", info.Title))

	if info.MainContent != "" {
		truncated := truncateText(info.MainContent, m.maxContextLength)
		parts = append(parts, fmt.Sprintf("**Основной контент:**\n%s", truncated))
	}

	if len(info.InteractiveElements) > 0 {
		parts = append(parts, "\n**Интерактивные элементы:**")
		for i, elem := range info.InteractiveElements {
			if i >= 20 { // Ограничиваем количество элементов
				parts = append(parts, fmt.Sprintf("... и еще %d элементов", len(info.InteractiveElements)-20))
				break
			}
			desc := fmt.Sprintf("- %s", elem.Type)
			if elem.Text != "" {
				desc += fmt.Sprintf(" с текстом: '%s'", elem.Text)
			}
			if elem.Placeholder != "" {
				desc += fmt.Sprintf(" (placeholder: '%s')", elem.Placeholder)
			}
			desc += fmt.Sprintf(" [селектор: %s]", elem.Selector)
			parts = append(parts, desc)
		}
	}

	if len(info.Links) > 0 && len(info.Links) <= 50 {
		parts = append(parts, "\n**Ссылки:**")
		for i, link := range info.Links {
			if i >= 20 {
				break
			}
			if link.Text != "" && link.Href != "" {
				parts = append(parts, fmt.Sprintf("- '%s' -> %s", link.Text, link.Href))
			}
		}
	}

	return strings.Join(parts, "\n")
}

// extractTitle извлекает заголовок страницы
func extractTitle(html string) string {
	titleStart := strings.Index(html, "<title>")
	if titleStart == -1 {
		return ""
	}
	titleStart += 7
	titleEnd := strings.Index(html[titleStart:], "</title>")
	if titleEnd == -1 {
		return ""
	}
	return strings.TrimSpace(html[titleStart : titleStart+titleEnd])
}

// extractMainContent извлекает основной контент страницы
// Это упрощенная реализация, в реальности можно использовать более сложные алгоритмы
func extractMainContent(html string, maxLength int) string {
	// Удаляем скрипты и стили
	html = removeScripts(html)
	html = removeStyles(html)

	// Извлекаем текст из основных тегов
	var textParts []string
	
	// Ищем текст в основных контейнерах
	tags := []string{"<main>", "<article>", "<section>", "<div class=\"content\">", "<div id=\"content\">"}
	for _, tag := range tags {
		if idx := strings.Index(html, tag); idx != -1 {
			endTag := strings.Replace(tag, "<", "</", 1)
			endIdx := strings.Index(html[idx:], endTag)
			if endIdx != -1 {
				content := html[idx : idx+endIdx]
				text := extractTextFromHTML(content)
				if text != "" {
					textParts = append(textParts, text)
				}
			}
		}
	}

	// Если не нашли в основных контейнерах, извлекаем из body
	if len(textParts) == 0 {
		bodyStart := strings.Index(html, "<body>")
		if bodyStart != -1 {
			bodyEnd := strings.Index(html[bodyStart:], "</body>")
			if bodyEnd != -1 {
				body := html[bodyStart : bodyStart+bodyEnd]
				text := extractTextFromHTML(body)
				textParts = append(textParts, text)
			}
		}
	}

	result := strings.Join(textParts, "\n\n")
	return truncateText(result, maxLength)
}

// extractTextFromHTML извлекает текст из HTML, удаляя теги
func extractTextFromHTML(html string) string {
	// Упрощенная реализация - удаляем все HTML теги
	result := html
	for {
		start := strings.Index(result, "<")
		if start == -1 {
			break
		}
		end := strings.Index(result[start:], ">")
		if end == -1 {
			break
		}
		result = result[:start] + " " + result[start+end+1:]
	}

	// Нормализуем пробелы
	result = strings.ReplaceAll(result, "\n", " ")
	result = strings.ReplaceAll(result, "\t", " ")
	for strings.Contains(result, "  ") {
		result = strings.ReplaceAll(result, "  ", " ")
	}

	return strings.TrimSpace(result)
}

// removeScripts удаляет скрипты из HTML
func removeScripts(html string) string {
	for strings.Contains(html, "<script") {
		start := strings.Index(html, "<script")
		end := strings.Index(html[start:], "</script>")
		if end == -1 {
			break
		}
		html = html[:start] + html[start+end+9:]
	}
	return html
}

// removeStyles удаляет стили из HTML
func removeStyles(html string) string {
	for strings.Contains(html, "<style") {
		start := strings.Index(html, "<style")
		end := strings.Index(html[start:], "</style>")
		if end == -1 {
			break
		}
		html = html[:start] + html[start+end+8:]
	}
	return html
}

// extractInteractiveElements извлекает интерактивные элементы
func extractInteractiveElements(html string) []InteractiveElement {
	var elements []InteractiveElement

	// Упрощенная реализация - ищем основные интерактивные элементы
	// В реальности нужно использовать парсер HTML (например, goquery)
	
	// Ищем кнопки
	elements = append(elements, findButtons(html)...)
	
	// Ищем поля ввода
	elements = append(elements, findInputs(html)...)
	
	// Ищем ссылки
	elements = append(elements, findClickableLinks(html)...)

	return elements
}

// findButtons находит кнопки на странице
func findButtons(html string) []InteractiveElement {
	var buttons []InteractiveElement
	// Упрощенная реализация - ищем теги button
	// В реальности нужно использовать более сложный парсинг
	return buttons
}

// findInputs находит поля ввода на странице
func findInputs(html string) []InteractiveElement {
	var inputs []InteractiveElement
	// Упрощенная реализация
	return inputs
}

// findClickableLinks находит кликабельные ссылки
func findClickableLinks(html string) []InteractiveElement {
	var links []InteractiveElement
	// Упрощенная реализация
	return links
}

// extractLinks извлекает ссылки со страницы
func extractLinks(html string) []Link {
	var links []Link
	// Упрощенная реализация
	return links
}

// extractForms извлекает формы со страницы
func extractForms(html string) []Form {
	var forms []Form
	// Упрощенная реализация
	return forms
}

// truncateText обрезает текст до указанной длины
func truncateText(text string, maxLength int) string {
	if len(text) <= maxLength {
		return text
	}
	return text[:maxLength] + "..."
}
