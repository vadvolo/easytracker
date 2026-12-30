package model

type Entry struct {
	ID       string   `json:"id"`       // строка-номер в файле (для позиционирования)
	Ticket   string   `json:"ticket"`   // номер вида "SITE-12" или ""
	Date     string   `json:"date"`     // из заголовка ## YYYY-MM-DD
	Text     string   `json:"text"`     // текст задачи без синтаксиса
	Status   string   `json:"status"`   // "open" | "done" | "paused"
	Tags     []string `json:"tags"`     // #tag
	Assignee string   `json:"assignee"` // @person (первый найденный)
	Priority string   `json:"priority"` // "high" | "med" | "low" | ""
	Note     string   `json:"note"`     // строка после > если есть
	Raw      string   `json:"raw"`      // исходная строка
}
