package storage

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"easytracker/internal/model"
)

var (
	// Регулярные выражения для парсинга
	dateHeaderRegex = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2})`)
	taskRegex       = regexp.MustCompile(`^- \[([x~\s])\] (.+)`)
	// Tag must start with a letter, so bare numbers like "#161" (e.g. "PR #161")
	// are kept as text, not treated as tags. Hyphens are allowed (#netstack-annet).
	tagRegex      = regexp.MustCompile(`#([A-Za-z][\w-]*)`)
	assigneeRegex = regexp.MustCompile(`@(\w+)`)
	priorityRegex = regexp.MustCompile(`!(high|med|low)`)
	noteRegex     = regexp.MustCompile(`^> (.+)`)
)

func ParseLog(content string) ([]model.Entry, error) {
	lines := strings.Split(content, "\n")
	var entries []model.Entry
	var currentDate string
	var lastEntry *model.Entry
	ticketKey := TicketKey(content)

	for lineNum, line := range lines {
		line = strings.TrimSpace(line)

		// Проверяем заголовок даты
		if match := dateHeaderRegex.FindStringSubmatch(line); match != nil {
			currentDate = match[1]
			continue
		}

		// Проверяем задачу
		if match := taskRegex.FindStringSubmatch(line); match != nil {
			status := match[1]
			text := match[2]

			ticket, text := SplitTicket(text, ticketKey)
			entry := parseEntry(lineNum+1, currentDate, status, text, line)
			entry.Ticket = ticket
			entries = append(entries, entry)
			lastEntry = &entries[len(entries)-1]
			continue
		}

		// Проверяем заметку к предыдущей задаче
		if lastEntry != nil && noteRegex.MatchString(line) {
			if match := noteRegex.FindStringSubmatch(line); match != nil {
				lastEntry.Note = match[1]
			}
			continue
		}

		// Любая другая строка сбрасывает контекст последней задачи
		if line != "" {
			lastEntry = nil
		}
	}

	return entries, nil
}

func parseEntry(lineNum int, date, status, text, raw string) model.Entry {
	entry := model.Entry{
		ID:   strconv.Itoa(lineNum),
		Date: date,
		Text: cleanText(text),
		Raw:  raw,
	}

	// Парсим статус
	switch status {
	case "x":
		entry.Status = "done"
	case "~":
		entry.Status = "paused"
	default:
		entry.Status = "open"
	}

	// Извлекаем теги
	tags := tagRegex.FindAllStringSubmatch(text, -1)
	for _, tag := range tags {
		entry.Tags = append(entry.Tags, tag[1])
	}

	// Извлекаем назначенного
	if match := assigneeRegex.FindStringSubmatch(text); match != nil {
		entry.Assignee = match[1]
	}

	// Извлекаем приоритет
	if match := priorityRegex.FindStringSubmatch(text); match != nil {
		entry.Priority = match[1]
	}

	return entry
}

func cleanText(text string) string {
	// Убираем теги, назначенных и приоритеты из текста
	text = tagRegex.ReplaceAllString(text, "")
	text = assigneeRegex.ReplaceAllString(text, "")
	text = priorityRegex.ReplaceAllString(text, "")

	// Убираем лишние пробелы
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)

	return text
}

func AppendEntry(content, date, text string) string {
	lines := strings.Split(content, "\n")

	// Ищем существующую секцию с датой
	dateHeader := "## " + date
	sectionStart := -1
	sectionEnd := len(lines)

	for i, line := range lines {
		if strings.TrimSpace(line) == dateHeader {
			sectionStart = i
			// Ищем конец секции (следующий заголовок даты или конец файла)
			for j := i + 1; j < len(lines); j++ {
				if dateHeaderRegex.MatchString(strings.TrimSpace(lines[j])) {
					sectionEnd = j
					break
				}
			}
			break
		}
	}

	newEntry := "- [ ] " + text

	if sectionStart == -1 {
		// Секция не найдена, добавляем в конец
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		lines = append(lines, dateHeader, "", newEntry)
	} else {
		// Секция найдена, добавляем задачу в конец секции
		insertPos := sectionEnd

		// Ищем последнюю задачу в секции
		for i := sectionStart + 1; i < sectionEnd; i++ {
			if taskRegex.MatchString(strings.TrimSpace(lines[i])) {
				insertPos = i + 1
				// Пропускаем заметки к задаче
				for j := insertPos; j < sectionEnd; j++ {
					if noteRegex.MatchString(strings.TrimSpace(lines[j])) {
						insertPos = j + 1
					} else {
						break
					}
				}
			}
		}

		// Вставляем новую задачу
		newLines := make([]string, 0, len(lines)+1)
		newLines = append(newLines, lines[:insertPos]...)
		newLines = append(newLines, newEntry)
		newLines = append(newLines, lines[insertPos:]...)
		lines = newLines
	}

	return strings.Join(lines, "\n")
}

// SetTaskStatus меняет статус задачи ("open" | "done" | "paused") и, если
// note не пуст, добавляет заметку под ней. Задача ищется по исходной строке
// raw; line нужен, чтобы различать одинаковые строки, и может устареть.
func SetTaskStatus(content string, line int, raw, status, note string) (string, error) {
	mark, ok := map[string]string{"open": " ", "done": "x", "paused": "~"}[status]
	if !ok {
		return "", fmt.Errorf("unknown status: %q", status)
	}

	raw = strings.TrimSpace(raw)
	if !taskRegex.MatchString(raw) {
		return "", fmt.Errorf("not a task line: %q", raw)
	}

	lines := strings.Split(content, "\n")
	idx := -1
	if line >= 1 && line <= len(lines) && strings.TrimSpace(lines[line-1]) == raw {
		idx = line - 1
	} else {
		for i, l := range lines {
			if strings.TrimSpace(l) != raw {
				continue
			}
			if idx != -1 {
				return "", fmt.Errorf("several identical tasks, line number is required: %q", raw)
			}
			idx = i
		}
	}
	if idx == -1 {
		return "", fmt.Errorf("task not found: %q", raw)
	}

	box := strings.Index(lines[idx], "- [")
	indent := lines[idx][:box]
	lines[idx] = lines[idx][:box+3] + mark + lines[idx][box+4:]

	if note = strings.Join(strings.Fields(note), " "); note != "" {
		pos := idx + 1
		for pos < len(lines) && noteRegex.MatchString(strings.TrimSpace(lines[pos])) {
			pos++
		}
		lines = append(lines[:pos], append([]string{indent + "  > " + note}, lines[pos:]...)...)
	}

	return strings.Join(lines, "\n"), nil
}

// GetTodayDate - публичная функция для получения сегодняшней даты в формате YYYY-MM-DD
func GetTodayDate() string {
	return time.Now().Format("2006-01-02")
}

// ExtractRequirements - извлекает секцию Requirements из Markdown содержимого
func ExtractRequirements(content string) string {
	lines := strings.Split(content, "\n")
	var requirementsLines []string
	inRequirements := false

	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Проверяем начало секции Requirements
		if strings.ToLower(line) == "## requirements" ||
			strings.ToLower(line) == "# requirements" {
			inRequirements = true
			requirementsLines = append(requirementsLines, line)
			continue
		}

		// Если мы в секции requirements
		if inRequirements {
			// Проверяем конец секции (новый заголовок уровня 1 или 2)
			if strings.HasPrefix(line, "## ") && !strings.HasPrefix(strings.ToLower(line), "## requirements") ||
				strings.HasPrefix(line, "# ") && !strings.HasPrefix(strings.ToLower(line), "# requirements") {
				break
			}
			requirementsLines = append(requirementsLines, line)
		}
	}

	if len(requirementsLines) == 0 {
		return "## Requirements\n\n<!-- Add your project requirements here -->\n"
	}

	return strings.Join(requirementsLines, "\n")
}

// UpdateRequirements - обновляет секцию Requirements в Markdown содержимом
func UpdateRequirements(content, newRequirements string) string {
	lines := strings.Split(content, "\n")
	var result []string
	inRequirements := false
	requirementsProcessed := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Проверяем начало секции Requirements
		if strings.ToLower(trimmed) == "## requirements" ||
			strings.ToLower(trimmed) == "# requirements" {
			inRequirements = true
			// Добавляем новые requirements
			requirementsLines := strings.Split(newRequirements, "\n")
			result = append(result, requirementsLines...)
			requirementsProcessed = true
			continue
		}

		// Если мы в секции requirements, пропускаем старые строки
		if inRequirements {
			// Проверяем конец секции
			if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(strings.ToLower(trimmed), "## requirements") ||
				strings.HasPrefix(trimmed, "# ") && !strings.HasPrefix(strings.ToLower(trimmed), "# requirements") {
				inRequirements = false
				result = append(result, line)
			}
			continue
		}

		result = append(result, line)
	}

	// Если секция requirements не была найдена, добавляем её в начало
	if !requirementsProcessed {
		titleFound := false
		var finalResult []string

		for _, line := range result {
			finalResult = append(finalResult, line)

			// Добавляем requirements после первого заголовка проекта
			if !titleFound && strings.HasPrefix(strings.TrimSpace(line), "# ") {
				titleFound = true
				finalResult = append(finalResult, "")
				requirementsLines := strings.Split(newRequirements, "\n")
				finalResult = append(finalResult, requirementsLines...)
				finalResult = append(finalResult, "")
			}
		}

		// Если заголовка нет, добавляем requirements в начало
		if !titleFound {
			requirementsLines := strings.Split(newRequirements, "\n")
			finalResult = append(requirementsLines, finalResult...)
		}

		result = finalResult
	}

	return strings.Join(result, "\n")
}

// extractSection returns the "## <name>" (or "# <name>") section of content,
// from its heading up to the next heading. Returns "" if the section is absent.
func extractSection(content, name string) string {
	lower := strings.ToLower(name)
	lines := strings.Split(content, "\n")
	var out []string
	in := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.ToLower(line) == "## "+lower || strings.ToLower(line) == "# "+lower {
			in = true
			out = append(out, line)
			continue
		}
		if in {
			if strings.HasPrefix(line, "## ") && !strings.HasPrefix(strings.ToLower(line), "## "+lower) ||
				strings.HasPrefix(line, "# ") && !strings.HasPrefix(strings.ToLower(line), "# "+lower) {
				break
			}
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// updateSection replaces the "## <name>" section with newContent. If the section
// is absent it is inserted after the first "# " title (or prepended if none).
func updateSection(content, name, newContent string) string {
	lower := strings.ToLower(name)
	lines := strings.Split(content, "\n")
	var result []string
	in := false
	processed := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.ToLower(t) == "## "+lower || strings.ToLower(t) == "# "+lower {
			in = true
			result = append(result, strings.Split(newContent, "\n")...)
			processed = true
			continue
		}
		if in {
			if strings.HasPrefix(t, "## ") && !strings.HasPrefix(strings.ToLower(t), "## "+lower) ||
				strings.HasPrefix(t, "# ") && !strings.HasPrefix(strings.ToLower(t), "# "+lower) {
				in = false
				result = append(result, line)
			}
			continue
		}
		result = append(result, line)
	}
	if !processed {
		titleFound := false
		var final []string
		for _, line := range result {
			final = append(final, line)
			if !titleFound && strings.HasPrefix(strings.TrimSpace(line), "# ") {
				titleFound = true
				final = append(final, "")
				final = append(final, strings.Split(newContent, "\n")...)
				final = append(final, "")
			}
		}
		if !titleFound {
			final = append(strings.Split(newContent, "\n"), final...)
		}
		result = final
	}
	return strings.Join(result, "\n")
}

// ExtractArchitecture извлекает секцию Architecture из Markdown содержимого.
func ExtractArchitecture(content string) string {
	s := extractSection(content, "Architecture")
	if strings.TrimSpace(s) == "" {
		return "## Architecture\n\n<!-- Describe the system architecture here -->\n"
	}
	return s
}

// UpdateArchitecture обновляет секцию Architecture в Markdown содержимом.
func UpdateArchitecture(content, newArchitecture string) string {
	return updateSection(content, "Architecture", newArchitecture)
}
