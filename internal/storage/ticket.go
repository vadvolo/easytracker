package storage

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Ключ проекта и последний выданный номер хранятся в самом файле, в
// комментарии, которого не видно в отрендеренном Markdown:
//
//	<!-- tickets: SITE-12 -->
//
// Номер задачи стоит в начале её текста: "- [ ] SITE-12 Починить форму".
// Номера не выдаются повторно, даже если задачу удалили.
var (
	ticketsRegex   = regexp.MustCompile(`(?m)^<!--[ \t]*tickets:[ \t]*([A-Z][A-Z0-9]{1,9})(?:-(\d{1,9}))?[ \t]*-->`)
	ticketKeyRegex = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
)

func ValidTicketKey(key string) bool { return ticketKeyRegex.MatchString(key) }

// TicketKey возвращает ключ проекта или "", если его ещё нет.
func TicketKey(content string) string {
	if m := ticketsRegex.FindStringSubmatch(content); m != nil {
		return m[1]
	}
	return ""
}

// SplitTicket отделяет номер от текста задачи. Номером считается только
// номер с ключом проекта, поэтому "UTF-8 в письмах" остаётся текстом.
func SplitTicket(text, key string) (ticket, rest string) {
	if key == "" || !strings.HasPrefix(text, key+"-") {
		return "", text
	}
	end := len(key) + 1
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == len(key)+1 || end < len(text) && text[end] != ' ' && text[end] != '\t' && text[end] != '\r' {
		return "", text
	}
	return text[:end], strings.TrimSpace(text[end:])
}

// lastTicket — наибольший номер: из комментария или из самих задач.
func lastTicket(content, key string) int {
	last := 0
	if m := ticketsRegex.FindStringSubmatch(content); m != nil {
		last, _ = strconv.Atoi(m[2])
	}
	for _, line := range strings.Split(content, "\n") {
		if m := taskRegex.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			ticket, _ := SplitTicket(m[2], key)
			if n, err := strconv.Atoi(strings.TrimPrefix(ticket, key+"-")); err == nil && n > last {
				last = n
			}
		}
	}
	return last
}

// SetTickets записывает в файл ключ и последний выданный номер.
func SetTickets(content, key string, last int) string {
	mark := fmt.Sprintf("<!-- tickets: %s-%d -->", key, last)
	if loc := ticketsRegex.FindStringIndex(content); loc != nil {
		return content[:loc[0]] + mark + content[loc[1]:]
	}
	// В начало файла, но после YAML-заголовка: Obsidian ждёт его первым.
	if strings.HasPrefix(content, "---\n") {
		if end := strings.Index(content, "\n---\n"); end >= 0 {
			end += len("\n---\n")
			return content[:end] + mark + "\n" + content[end:]
		}
	}
	return mark + "\n" + content
}

// AddTask добавляет задачу с новым номером. defaultKey нужен проектам, у
// которых ключа ещё нет.
func AddTask(content, date, text, defaultKey string) (updated, ticket string) {
	key := TicketKey(content)
	if key == "" {
		key = defaultKey
	}
	n := lastTicket(content, key) + 1
	ticket = fmt.Sprintf("%s-%d", key, n)
	return AppendEntry(SetTickets(content, key, n), date, ticket+" "+text), ticket
}

// AssignTickets выдаёт номера открытым и отложенным задачам без номера.
// Выполненные не трогает. Без ключа (ни в файле, ни в defaultKey) возвращает
// content как есть.
func AssignTickets(content, defaultKey string) string {
	key := TicketKey(content)
	if key == "" {
		key = defaultKey
	}
	if key == "" {
		return content
	}
	last := lastTicket(content, key)
	lines := strings.Split(content, "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			if fence == "" {
				fence = t[:3]
			} else if t[:3] == fence {
				fence = ""
			}
			continue
		}
		m := taskRegex.FindStringSubmatch(t)
		if fence != "" || m == nil || m[1] == "x" {
			continue
		}
		if ticket, _ := SplitTicket(m[2], key); ticket != "" {
			continue
		}
		last++
		at := strings.Index(line, "- [") + len("- [ ] ")
		lines[i] = fmt.Sprintf("%s%s-%d %s", line[:at], key, last, line[at:])
	}
	return SetTickets(strings.Join(lines, "\n"), key, last)
}

// SuggestTicketKey подбирает ключ по id проекта: "site" → SITE, "my-web-shop"
// → MWS. Занятые другими проектами ключи пропускает.
func SuggestTicketKey(st Storage, id string) (string, error) {
	taken, err := takenTicketKeys(st, id)
	if err != nil {
		return "", err
	}
	letters := func(s string) string {
		return strings.TrimLeft(strings.ToUpper(strings.ReplaceAll(s, "-", "")), "0123456789")
	}
	all := letters(id)

	base := ""
	for _, word := range strings.Split(id, "-") {
		if word != "" {
			base += word[:1]
		}
	}
	base = letters(base)
	if len(base) < 2 {
		if base = all; len(base) > 5 {
			base = base[:4]
		}
	}
	if len(base) > 6 {
		base = base[:6]
	}
	if !ValidTicketKey(base) {
		base = "TASK"
	}

	candidates := []string{base}
	for n := 3; n <= len(all) && n <= 6; n++ {
		candidates = append(candidates, all[:n])
	}
	for _, key := range candidates {
		if ValidTicketKey(key) && !taken[key] {
			return key, nil
		}
	}
	for n := 2; ; n++ {
		if key := base + strconv.Itoa(n); !taken[key] {
			return key, nil
		}
	}
}

// TicketKeyTaken сообщает, есть ли такой ключ у другого проекта.
func TicketKeyTaken(st Storage, id, key string) (bool, error) {
	taken, err := takenTicketKeys(st, id)
	return taken[key], err
}

func takenTicketKeys(st Storage, exceptID string) (map[string]bool, error) {
	projects, err := st.List()
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, p := range projects {
		if p.ID == exceptID {
			continue
		}
		content, err := st.Read(p.ID)
		if err != nil {
			return nil, err
		}
		if key := TicketKey(content); key != "" {
			taken[key] = true
		}
	}
	return taken, nil
}
