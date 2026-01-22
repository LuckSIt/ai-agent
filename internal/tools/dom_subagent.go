package tools

import (
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// DOMSubAgent специализированный агент для анализа DOM
type DOMSubAgent struct {
	browser BrowserContext
}

// NewDOMSubAgent создает новый DOM sub-agent
func NewDOMSubAgent(browser BrowserContext) *DOMSubAgent {
	return &DOMSubAgent{browser: browser}
}

// QueryDOM анализирует DOM и отвечает на запросы о структуре страницы
func (d *DOMSubAgent) QueryDOM(query string) (string, error) {
	html, err := d.browser.GetHTML()
	if err != nil {
		return "", fmt.Errorf("failed to get HTML: %w", err)
	}

	// Парсим HTML с помощью goquery
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", fmt.Errorf("failed to parse HTML: %w", err)
	}

	// Анализируем запрос и извлекаем релевантную информацию
	result := d.analyzeQuery(doc, query)

	return result, nil
}

// analyzeQuery анализирует запрос и извлекает информацию из DOM
func (d *DOMSubAgent) analyzeQuery(doc *goquery.Document, query string) string {
	queryLower := strings.ToLower(query)
	var results []string

	// Определяем тип запроса и извлекаем соответствующую информацию
	if strings.Contains(queryLower, "кнопк") || strings.Contains(queryLower, "button") ||
		strings.Contains(queryLower, "отклик") {
		results = append(results, d.findButtons(doc)...)
	}

	if strings.Contains(queryLower, "поле") || strings.Contains(queryLower, "input") || strings.Contains(queryLower, "ввод") {
		results = append(results, d.findInputs(doc)...)
	}

	if strings.Contains(queryLower, "ссылка") || strings.Contains(queryLower, "link") || 
		strings.Contains(queryLower, "профиль") || strings.Contains(queryLower, "резюме") ||
		strings.Contains(queryLower, "вход") || strings.Contains(queryLower, "логин") ||
		strings.Contains(queryLower, "аккаунт") || strings.Contains(queryLower, "кабинет") {
		results = append(results, d.findLinks(doc)...)
	}

	if strings.Contains(queryLower, "форма") || strings.Contains(queryLower, "form") {
		results = append(results, d.findForms(doc)...)
	}

	// Поиск модальных окон (особенно важно для форм отклика на hh.ru)
	if strings.Contains(queryLower, "модал") || strings.Contains(queryLower, "modal") || 
		strings.Contains(queryLower, "окно") || strings.Contains(queryLower, "dialog") ||
		strings.Contains(queryLower, "поле") || strings.Contains(queryLower, "textarea") {
		results = append(results, d.findModals(doc)...)
	}

	if strings.Contains(queryLower, "текст") || strings.Contains(queryLower, "text") || strings.Contains(queryLower, "содержан") {
		results = append(results, d.extractTextContent(doc)...)
	}

	// Специальная обработка для резюме на hh.ru
	if strings.Contains(queryLower, "резюме") || strings.Contains(queryLower, "resume") ||
		strings.Contains(queryLower, "опыт работ") || strings.Contains(queryLower, "навык") ||
		strings.Contains(queryLower, "образован") || strings.Contains(queryLower, "компетенц") {
		results = append(results, d.extractResumeInfo(doc)...)
	}

	// Специальная обработка для вакансий на hh.ru
	if strings.Contains(queryLower, "ваканс") || strings.Contains(queryLower, "vacancy") || 
		strings.Contains(queryLower, "должность") || strings.Contains(queryLower, "компания") ||
		strings.Contains(queryLower, "зарплат") || strings.Contains(queryLower, "salary") {
		results = append(results, d.findVacancies(doc)...)
	}

	// Специальная обработка для страницы вакансии (детальная информация)
	if strings.Contains(queryLower, "название ваканс") || strings.Contains(queryLower, "описание ваканс") ||
		strings.Contains(queryLower, "требован") || strings.Contains(queryLower, "обязанност") {
		results = append(results, d.extractVacancyDetails(doc)...)
	}

	// Если не нашли специфичных элементов, делаем общий анализ
	if len(results) == 0 {
		results = append(results, d.generalAnalysis(doc, query)...)
	}

	if len(results) == 0 {
		return "Не удалось найти элементы, соответствующие запросу: " + query
	}

	return strings.Join(results, "\n\n")
}

// findButtons находит кнопки на странице
func (d *DOMSubAgent) findButtons(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Кнопки на странице:**")

	// Ищем кнопки "Откликнуться" (они могут быть ссылками или кнопками)
	doc.Find("a[href*='vacancy_response'], a[href*='negotiations'], [data-qa*='response']").Each(func(i int, s *goquery.Selection) {
		if i >= 5 {
			return
		}
		text := strings.TrimSpace(s.Text())
		if strings.Contains(strings.ToLower(text), "отклик") {
			href, _ := s.Attr("href")
			selector := d.generateSelector(s)
			visible := d.isElementVisible(s)
			
			desc := fmt.Sprintf("Кнопка 'Откликнуться': ")
			if href != "" {
				desc += fmt.Sprintf("[ссылка: %s] ", href)
			}
			desc += fmt.Sprintf("[селектор: %s]", selector)
			if !visible {
				desc += " (скрыт)"
			} else {
				desc += " (видим)"
			}
			results = append(results, desc)
		}
	})
	

	doc.Find("button, [role='button'], input[type='submit'], input[type='button']").Each(func(i int, s *goquery.Selection) {
		if i >= 20 { // Ограничиваем количество
			return
		}

		text := strings.TrimSpace(s.Text())
		// Пропускаем кнопки "Откликнуться", которые уже были добавлены
		if strings.Contains(strings.ToLower(text), "отклик") {
			// Проверяем, не добавлена ли уже эта кнопка
			alreadyAdded := false
			for _, existing := range results {
				if strings.Contains(existing, text) {
					alreadyAdded = true
					break
				}
			}
			if alreadyAdded {
				return
			}
		}

		selector := d.generateSelector(s)
		
		// Проверяем видимость через CSS свойства (goquery не поддерживает :visible)
		visible := d.isElementVisible(s)

		desc := fmt.Sprintf("%d. ", i+1)
		if text != "" {
			desc += fmt.Sprintf("Текст: '%s'", text)
		}
		desc += fmt.Sprintf(" [селектор: %s]", selector)
		if !visible {
			desc += " (скрыт)"
		} else {
			desc += " (видим)"
		}

		results = append(results, desc)
	})

	return results
}

// findInputs находит поля ввода
func (d *DOMSubAgent) findInputs(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Поля ввода на странице:**")

	// Сначала ищем textarea (особенно для сопроводительных писем в модальных окнах)
	doc.Find("textarea").Each(func(i int, s *goquery.Selection) {
		if i >= 5 {
			return
		}
		placeholder, _ := s.Attr("placeholder")
		name, _ := s.Attr("name")
		dataQa, _ := s.Attr("data-qa")
		visible := d.isElementVisible(s)
		selector := d.generateSelector(s)
		
		desc := "Textarea"
		if placeholder != "" {
			desc += fmt.Sprintf(" (placeholder: '%s')", placeholder)
		}
		if name != "" {
			desc += fmt.Sprintf(" (name: '%s')", name)
		}
		if dataQa != "" {
			desc += fmt.Sprintf(" (data-qa: '%s')", dataQa)
		}
		desc += fmt.Sprintf(" [селектор: %s]", selector)
		if !visible {
			desc += " (скрыт)"
		} else {
			desc += " (видим)"
		}
		results = append(results, desc)
	})

	doc.Find("input, textarea, select").Each(func(i int, s *goquery.Selection) {
		if i >= 20 {
			return
		}

		inputType, _ := s.Attr("type")
		// Пропускаем скрытые поля
		if inputType == "hidden" {
			return
		}
		
		placeholder, _ := s.Attr("placeholder")
		name, _ := s.Attr("name")
		selector := d.generateSelector(s)
		visible := d.isElementVisible(s)

		desc := fmt.Sprintf("%d. ", i+1)
		if inputType != "" {
			desc += fmt.Sprintf("Тип: %s", inputType)
		}
		if placeholder != "" {
			desc += fmt.Sprintf(", placeholder: '%s'", placeholder)
		}
		if name != "" {
			desc += fmt.Sprintf(", name: '%s'", name)
		}
		desc += fmt.Sprintf(" [селектор: %s]", selector)
		if !visible {
			desc += " (скрыт)"
		} else {
			desc += " (видим)"
		}

		results = append(results, desc)
	})

	return results
}

// findLinks находит ссылки
func (d *DOMSubAgent) findLinks(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Ссылки на странице:**")

	doc.Find("a[href]").Each(func(i int, s *goquery.Selection) {
		if i >= 30 { // Увеличиваем лимит для ссылок
			return
		}

		href, _ := s.Attr("href")
		text := strings.TrimSpace(s.Text())
		selector := d.generateSelector(s)
		visible := d.isElementVisible(s)

		desc := fmt.Sprintf("%d. ", i+1)
		if text != "" {
			desc += fmt.Sprintf("'%s'", text)
		}
		desc += fmt.Sprintf(" -> %s [селектор: %s]", href, selector)
		if !visible {
			desc += " (скрыт)"
		} else {
			desc += " (видим)"
		}

		results = append(results, desc)
	})

	return results
}

// findForms находит формы
func (d *DOMSubAgent) findForms(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Формы на странице:**")

	doc.Find("form").Each(func(i int, s *goquery.Selection) {
		if i >= 10 {
			return
		}

		action, _ := s.Attr("action")
		method, _ := s.Attr("method")
		selector := d.generateSelector(s)

		desc := fmt.Sprintf("%d. ", i+1)
		if action != "" {
			desc += fmt.Sprintf("action: %s", action)
		}
		if method != "" {
			desc += fmt.Sprintf(", method: %s", method)
		}
		desc += fmt.Sprintf(" [селектор: %s]", selector)

		results = append(results, desc)
	})

	return results
}

// findModals находит модальные окна и элементы внутри них
func (d *DOMSubAgent) findModals(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Модальные окна и элементы внутри них:**")

	// Ищем модальные окна по различным селекторам
	modalSelectors := []string{
		"[role='dialog']",
		".modal",
		"[class*='modal']",
		"[class*='dialog']",
		"[class*='popup']",
		"[data-qa*='modal']",
		"[data-qa*='dialog']",
	}

	foundModals := false
	for _, sel := range modalSelectors {
		doc.Find(sel).Each(func(i int, modal *goquery.Selection) {
			if i >= 3 {
				return
			}
			if !d.isElementVisible(modal) {
				return
			}
			foundModals = true
			
			// Ищем элементы внутри модального окна
			modalTitle := modal.Find("h1, h2, h3, [class*='title'], [class*='header']").First().Text()
			if modalTitle != "" {
				results = append(results, fmt.Sprintf("Модальное окно: '%s'", strings.TrimSpace(modalTitle)))
			} else {
				results = append(results, "Модальное окно найдено")
			}
			
			// Ищем textarea внутри модального окна (для сопроводительного письма)
			modal.Find("textarea").Each(func(j int, textarea *goquery.Selection) {
				if j >= 3 {
					return
				}
				placeholder, _ := textarea.Attr("placeholder")
				dataQa, _ := textarea.Attr("data-qa")
				visible := d.isElementVisible(textarea)
				selector := d.generateSelector(textarea)
				
				desc := "  Textarea в модальном окне"
				if placeholder != "" {
					desc += fmt.Sprintf(" (placeholder: '%s')", placeholder)
				}
				if dataQa != "" {
					desc += fmt.Sprintf(" (data-qa: '%s')", dataQa)
				}
			desc += fmt.Sprintf(" [селектор: %s]", selector)
			if !visible {
				desc += " (скрыт)"
			} else {
				desc += " (видим)"
			}
			results = append(results, desc)
			})
			
			// Ищем кнопки внутри модального окна
			modal.Find("button, [role='button']").Each(func(j int, btn *goquery.Selection) {
				if j >= 5 {
					return
				}
				btnText := strings.TrimSpace(btn.Text())
				if strings.Contains(strings.ToLower(btnText), "отклик") || 
				   strings.Contains(strings.ToLower(btnText), "отправ") ||
				   strings.Contains(strings.ToLower(btnText), "submit") {
					visible := d.isElementVisible(btn)
					selector := d.generateSelector(btn)
					desc := fmt.Sprintf("  Кнопка '%s' [селектор: %s]", btnText, selector)
					if !visible {
						desc += " (скрыт)"
					} else {
						desc += " (видим)"
					}
					results = append(results, desc)
				}
			})
		})
	}
	
	// Если модальных окон не найдено, но есть textarea на странице, показываем их
	if !foundModals {
		doc.Find("textarea").Each(func(i int, s *goquery.Selection) {
			if i >= 3 {
				return
			}
			visible := d.isElementVisible(s)
			if !visible {
				return
			}
			placeholder, _ := s.Attr("placeholder")
			dataQa, _ := s.Attr("data-qa")
			selector := d.generateSelector(s)
			
			desc := "Textarea на странице"
			if placeholder != "" {
				desc += fmt.Sprintf(" (placeholder: '%s')", placeholder)
			}
			if dataQa != "" {
				desc += fmt.Sprintf(" (data-qa: '%s')", dataQa)
			}
			desc += fmt.Sprintf(" [селектор: %s] (видим)", selector)
			results = append(results, desc)
		})
	}

	if len(results) == 1 {
		results = append(results, "Модальные окна не найдены")
	}

	return results
}

// extractTextContent извлекает текстовое содержимое
func (d *DOMSubAgent) extractTextContent(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Текстовое содержимое страницы:**")

	// Извлекаем текст из основных контейнеров
	mainContent := doc.Find("main, article, [role='main']").First()
	if mainContent.Length() > 0 {
		text := strings.TrimSpace(mainContent.Text())
		if len(text) > 2000 {
			text = text[:2000] + "..."
		}
		results = append(results, text)
	} else {
		// Если нет main, берем из body
		bodyText := strings.TrimSpace(doc.Find("body").Text())
		if len(bodyText) > 2000 {
			bodyText = bodyText[:2000] + "..."
		}
		results = append(results, bodyText)
	}

	return results
}

// extractResumeInfo извлекает информацию о резюме на hh.ru
func (d *DOMSubAgent) extractResumeInfo(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Информация о резюме:**")

	// Ищем заголовок резюме (обычно в h1 или специальных блоках)
	title := doc.Find("h1").First().Text()
	if title != "" {
		results = append(results, fmt.Sprintf("Должность: %s", strings.TrimSpace(title)))
	}

	// Ищем имя и контакты
	name := doc.Find("[data-qa='resume-personal-name'], .resume-header__name").First().Text()
	if name == "" {
		// Пробуем найти через другие селекторы
		name = doc.Find("h1").First().Text()
	}
	if name != "" {
		results = append(results, fmt.Sprintf("Имя: %s", strings.TrimSpace(name)))
	}

	// Извлекаем текст из основных блоков резюме
	// Ищем блоки с опытом работы, навыками и т.д.
	doc.Find("section, [data-qa*='resume'], .resume-block").Each(func(i int, s *goquery.Selection) {
		if i >= 10 {
			return
		}
		visible := d.isElementVisible(s)
		if !visible {
			return
		}

		// Ищем заголовок секции
		sectionTitle := s.Find("h2, h3, .resume-block__title, [data-qa*='title']").First().Text()
		sectionText := strings.TrimSpace(s.Text())

		if sectionText != "" && len(sectionText) > 20 {
			if sectionTitle != "" {
				results = append(results, fmt.Sprintf("\n**%s:**", strings.TrimSpace(sectionTitle)))
			}
			// Ограничиваем длину текста секции
			if len(sectionText) > 1000 {
				sectionText = sectionText[:1000] + "..."
			}
			results = append(results, sectionText)
		}
	})

	// Если не нашли структурированные блоки, извлекаем весь текст из main
	if len(results) <= 2 {
		mainText := doc.Find("main, [role='main']").First().Text()
		if mainText != "" {
			mainText = strings.TrimSpace(mainText)
			if len(mainText) > 3000 {
				mainText = mainText[:3000] + "..."
			}
			results = append(results, "\n**Полное содержимое:**", mainText)
		}
	}

	return results
}

// extractVacancyDetails извлекает детальную информацию о вакансии
func (d *DOMSubAgent) extractVacancyDetails(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Детальная информация о вакансии:**")

	// Название вакансии
	title := doc.Find("h1, [data-qa='vacancy-title'], .vacancy-title").First().Text()
	if title != "" {
		results = append(results, fmt.Sprintf("Название: %s", strings.TrimSpace(title)))
	}

	// Компания
	company := doc.Find("[data-qa='vacancy-company-name'], .vacancy-company-name, a[href*='/employer/']").First().Text()
	if company != "" {
		results = append(results, fmt.Sprintf("Компания: %s", strings.TrimSpace(company)))
	}

	// Зарплата
	salary := doc.Find("[data-qa='vacancy-salary'], .vacancy-salary").First().Text()
	if salary != "" {
		results = append(results, fmt.Sprintf("Зарплата: %s", strings.TrimSpace(salary)))
	}

	// Описание вакансии
	description := doc.Find("[data-qa='vacancy-description'], .vacancy-description, .g-user-content").First().Text()
	if description != "" {
		desc := strings.TrimSpace(description)
		if len(desc) > 2000 {
			desc = desc[:2000] + "..."
		}
		results = append(results, "\n**Описание:**", desc)
	}

	// Требования
	requirements := doc.Find("[data-qa='vacancy-requirements'], .vacancy-requirements").First().Text()
	if requirements == "" {
		// Пробуем найти через другие селекторы
		doc.Find("h2, h3").Each(func(i int, s *goquery.Selection) {
			text := strings.ToLower(s.Text())
			if strings.Contains(text, "требован") || strings.Contains(text, "навык") {
				nextText := s.Next().Text()
				if nextText != "" {
					requirements = nextText
					return
				}
			}
		})
	}
	if requirements != "" {
		req := strings.TrimSpace(requirements)
		if len(req) > 1000 {
			req = req[:1000] + "..."
		}
		results = append(results, "\n**Требования:**", req)
	}

	// Если не нашли структурированную информацию, извлекаем из main
	if len(results) <= 3 {
		mainText := doc.Find("main, [role='main']").First().Text()
		if mainText != "" {
			mainText = strings.TrimSpace(mainText)
			if len(mainText) > 3000 {
				mainText = mainText[:3000] + "..."
			}
			results = append(results, "\n**Полное описание:**", mainText)
		}
	}

	return results
}

// generalAnalysis выполняет общий анализ страницы
func (d *DOMSubAgent) generalAnalysis(doc *goquery.Document, query string) []string {
	var results []string
	results = append(results, "**Общий анализ страницы:**")

	// Заголовок
	title := doc.Find("title").Text()
	if title != "" {
		results = append(results, fmt.Sprintf("Заголовок: %s", title))
	}

	// H1 заголовки
	doc.Find("h1").Each(func(i int, s *goquery.Selection) {
		if i < 5 {
			results = append(results, fmt.Sprintf("H1: %s", strings.TrimSpace(s.Text())))
		}
	})

	// Количество интерактивных элементов
	buttonCount := doc.Find("button, [role='button']").Length()
	inputCount := doc.Find("input, textarea, select").Length()
	linkCount := doc.Find("a[href]").Length()

	results = append(results, fmt.Sprintf("Элементы: %d кнопок, %d полей ввода, %d ссылок", buttonCount, inputCount, linkCount))

	return results
}

// generateSelector генерирует CSS селектор для элемента
func (d *DOMSubAgent) generateSelector(s *goquery.Selection) string {
	// Пробуем использовать ID
	if id, exists := s.Attr("id"); exists && id != "" {
		return "#" + id
	}

	// Пробуем использовать data-qa атрибут (часто используется на hh.ru)
	if dataQa, exists := s.Attr("data-qa"); exists && dataQa != "" {
		return fmt.Sprintf("[data-qa='%s']", dataQa)
	}

	// Для ссылок используем более гибкий селектор по href
	tagName := goquery.NodeName(s)
	if tagName == "a" {
		if href, exists := s.Attr("href"); exists && href != "" {
			// Убираем параметры запроса для более гибкого поиска
			hrefPath := strings.Split(href, "?")[0]
			if hrefPath != "" && hrefPath != "/" {
				// Используем часть пути для селектора
				return fmt.Sprintf("a[href*='%s']", hrefPath)
			}
		}
	}

	// Пробуем использовать классы
	if class, exists := s.Attr("class"); exists && class != "" {
		classes := strings.Fields(class)
		if len(classes) > 0 {
			return "." + strings.ReplaceAll(classes[0], " ", ".")
		}
	}

	// Используем имя тега
	if tagName != "" {
		// Пробуем добавить атрибуты для уникальности
		if name, exists := s.Attr("name"); exists && name != "" {
			return fmt.Sprintf("%s[name='%s']", tagName, name)
		}
		return tagName
	}

	return "element"
}

// isElementVisible проверяет, видим ли элемент (упрощенная проверка через CSS)
func (d *DOMSubAgent) isElementVisible(s *goquery.Selection) bool {
	// Проверяем display и visibility через style атрибут
	style, _ := s.Attr("style")
	if strings.Contains(style, "display: none") || strings.Contains(style, "visibility: hidden") {
		return false
	}
	
	// Проверяем, есть ли класс, который скрывает элемент
	class, _ := s.Attr("class")
	if strings.Contains(class, "hidden") || strings.Contains(class, "display-none") {
		return false
	}
	
	// По умолчанию считаем видимым (точная проверка требует JavaScript)
	return true
}

// findVacancies находит вакансии на странице hh.ru
func (d *DOMSubAgent) findVacancies(doc *goquery.Document) []string {
	var results []string
	results = append(results, "**Вакансии на странице:**")

	// Ищем карточки вакансий на hh.ru - они обычно в элементах с классами, содержащими "vacancy" или "serp-item"
	// Также ищем ссылки на вакансии, которые содержат /vacancy/ в href
	doc.Find("a[href*='/vacancy/']").Each(func(i int, s *goquery.Selection) {
		if i >= 20 { // Ограничиваем количество
			return
		}

		href, _ := s.Attr("href")
		text := strings.TrimSpace(s.Text())
		visible := d.isElementVisible(s)

		// Пропускаем скрытые элементы
		if !visible {
			return
		}

		// Пропускаем служебные ссылки
		if strings.Contains(href, "hhtmFrom") && text == "" {
			return
		}

		// Ищем родительский контейнер вакансии для извлечения дополнительной информации
		parent := s.ParentsUntil("body").First()
		
		// Пытаемся найти название компании и зарплату в родительских элементах
		company := ""
		salary := ""
		
		// Ищем компанию (обычно рядом с ссылкой на вакансию)
		parent.Find("a[href*='/employer/']").Each(func(j int, companyLink *goquery.Selection) {
			if j == 0 {
				company = strings.TrimSpace(companyLink.Text())
			}
		})
		
		// Ищем зарплату (обычно в span или div с определенными классами)
		parent.Find("[data-qa*='salary'], .vacancy-serp-item__compensation, [class*='salary']").Each(func(j int, salaryElem *goquery.Selection) {
			if j == 0 {
				salary = strings.TrimSpace(salaryElem.Text())
			}
		})

		desc := fmt.Sprintf("%d. ", i+1)
		if text != "" {
			desc += fmt.Sprintf("**%s**", text)
		}
		if company != "" {
			desc += fmt.Sprintf(" | Компания: %s", company)
		}
		if salary != "" {
			desc += fmt.Sprintf(" | Зарплата: %s", salary)
		}
		desc += fmt.Sprintf(" | [Ссылка: %s]", href)
		
		// Ищем кнопку "Откликнуться" для этой вакансии
		responseLink := parent.Find("a[href*='/applicant/vacancy_response']").First()
		if responseLink.Length() > 0 {
			responseHref, _ := responseLink.Attr("href")
			desc += fmt.Sprintf(" | [Откликнуться: %s]", responseHref)
		}

		results = append(results, desc)
	})

	if len(results) == 1 {
		results = append(results, "Вакансии не найдены на странице")
	}

	return results
}
