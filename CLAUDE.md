# CLAUDE.md — EasyTracker

Это руководство для AI-агента (Claude Code или другого) по разработке EasyTracker — минималистичного инструмента ведения задач и проектов в формате Markdown-лога.

---

## Концепция продукта

EasyTracker — это не таск-менеджер в привычном смысле. Нет досок, нет карточек, нет drag-and-drop. Вместо этого — текстовый лог в формате Markdown, который пользователь ведёт как дневник разработчика или капитанский журнал.

Ключевая идея: **задача — это строка или абзац в Markdown-файле проекта**. Статус, приоритет и метаданные выражаются через синтаксис Markdown + минимальные соглашения (conventions), а не через UI-формы.

### Пример формата записи

```markdown
## 2025-06-12

- [x] Настроить CI/CD пайплайн
- [ ] Написать тесты для auth модуля  #backend @ivan !high
- [ ] Ревью PR #42
  > Ждём ответа от команды, блокер — см. ticket-99

## 2025-06-10

- [x] Деплой на staging
- [~] Рефакторинг middleware  #backend
  > Отложено до следующего спринта
```

**Соглашения по тегам:**
- `[x]` — выполнено
- `[ ]` — открыто
- `[~]` — отложено / в процессе
- `#tag` — тег/категория
- `@person` — ответственный
- `!high` / `!med` / `!low` — приоритет
- `> текст` — заметка/блокер к задаче

---

## Стек

| Слой | Технология |
|---|---|
| Backend | Go (Golang), стандартная библиотека + минимум зависимостей |
| Frontend | Vanilla JS + HTML/CSS (или легкий фреймворк типа Preact если нужна реактивность) |
| Хранилище (server mode) | Файловая система сервера: один `.md` файл = один проект |
| Хранилище (local mode) | Произвольная директория на машине пользователя: `.md` и `.txt` файлы |
| API | REST JSON over HTTP |
| Рендеринг MD | [goldmark](https://github.com/yuin/goldmark) на бэкенде |

**Принцип минимализма:** не добавлять зависимости без явной причины. Предпочитать стандартную библиотеку Go.

---

## Структура проекта

```
easytracker/
├── CLAUDE.md                  # этот файл
├── README.md
├── go.mod
├── go.sum
├── main.go                    # точка входа, настройка сервера
├── internal/
│   ├── config/
│   │   └── config.go          # режим работы, пути, настройки
│   ├── handler/
│   │   ├── projects.go        # CRUD проектов
│   │   ├── entries.go         # чтение/запись записей внутри проекта
│   │   ├── watch.go           # SSE эндпоинт для live-reload (local mode)
│   │   └── middleware.go      # логирование, CORS, ошибки
│   ├── storage/
│   │   ├── storage.go         # интерфейс Storage
│   │   ├── fs.go              # реализация: работа с файловой системой
│   │   ├── watcher.go         # fsnotify-обёртка для local mode
│   │   └── parser.go          # парсинг Markdown-лога в структуры
│   └── model/
│       ├── project.go
│       └── entry.go
├── web/
│   ├── index.html
│   ├── app.js                 # вся логика SPA
│   └── style.css
└── data/                      # директория с файлами проектов (server mode, gitignore)
    └── .gitkeep
```

---

## Backend

### Запуск

```bash
# Server mode (default) — данные в ./data/
go run main.go

# Local mode — указываем произвольную директорию с файлами
go run main.go --local /Users/me/notes/work
# или через env:
LOCAL_DIR=/Users/me/notes/work go run main.go
```

### Конфигурация (env переменные)

```
PORT=8080              # порт сервера (default: 8080)
DATA_DIR=./data        # директория хранения файлов (server mode)
LOCAL_DIR=             # путь к локальной директории (включает local mode)
EXTENSIONS=.md,.txt    # расширения файлов для сканирования (default: .md)
```

---

## Local Mode

### Идея

В local mode сервер работает как тонкая прослойка между браузером и произвольной папкой на диске пользователя. Файлы в этой папке можно редактировать **одновременно** в EasyTracker и в любом внешнем редакторе (VSCode, Obsidian, Vim) — изменения видны в реальном времени с обеих сторон.

```
┌───────────────────┐          ┌─────────────────────────┐
│   EasyTracker     │◄──SSE────│   Go сервер             │
│   (браузер)       │──save───►│   (localhost:8080)      │
└───────────────────┘          └──────────┬──────────────┘
                                           │ read/write
                                    ┌──────▼──────────┐
                                    │  ~/notes/work/  │
                                    │  project-a.md   │◄── VSCode
                                    │  project-b.txt  │◄── Obsidian
                                    │  ideas.md       │◄── Vim
                                    └─────────────────┘
```

### Включение local mode

Local mode включается автоматически если задан `LOCAL_DIR` (env) или флаг `--local <path>`.

```go
// config/config.go
type Config struct {
    Port       string
    DataDir    string   // server mode
    LocalDir   string   // local mode (если не пусто — local mode активен)
    Extensions []string // default: [".md", ".txt"]
    IsLocal    bool     // LocalDir != ""
}
```

### Поддерживаемые расширения файлов

В local mode сканируются файлы с расширениями из `EXTENSIONS`. По умолчанию: `.md` и `.txt`.

Формат записей одинаков для обоих типов файлов — парсер не зависит от расширения.

### Интерфейс хранилища (storage/storage.go)

Оба режима реализуют один интерфейс:

```go
type Storage interface {
    List() ([]model.Project, error)
    Read(id string) (string, error)
    Write(id, content string) error
    Delete(id string) error
    // Watch возвращает канал событий об изменениях файлов извне.
    // В server mode — возвращает nil (watcher не нужен).
    Watch() <-chan WatchEvent
}

type WatchEvent struct {
    ProjectID string // какой файл изменился
    Op        string // "write" | "delete" | "create"
}
```

`fs.go` реализует `Storage`. Режим (server vs local) отличается только источником `dataDir` и набором `extensions` — логика работы с файлами идентична.

### File watcher (storage/watcher.go)

В local mode сервер следит за директорией через `fsnotify` и уведомляет браузер об изменениях через SSE.

```go
// Зависимость: github.com/fsnotify/fsnotify
// Это единственная дополнительная зависимость для local mode.

func NewWatcher(dir string, extensions []string) (*Watcher, error)
func (w *Watcher) Events() <-chan WatchEvent
func (w *Watcher) Close()
```

**Дебаунс:** события от fsnotify группируются с задержкой 300ms — редакторы часто пишут файл несколькими операциями подряд (write + chmod + rename).

### SSE эндпоинт (handler/watch.go)

```
GET /api/watch   — Server-Sent Events поток изменений файлов
```

Событие:
```
event: file-changed
data: {"project_id": "my-project", "op": "write"}
```

В server mode эндпоинт возвращает `204 No Content` (watcher не запущен).

### Live-reload в браузере (app.js)

```javascript
// GET /api/info возвращает { "mode": "local" | "server" }
const info = await fetch('/api/info').then(r => r.json());

if (info.mode === 'local') {
    const es = new EventSource('/api/watch');
    es.addEventListener('file-changed', (e) => {
        const { project_id } = JSON.parse(e.data);
        if (project_id === currentProjectId) {
            if (hasUnsavedChanges) {
                showConflictBanner();  // см. ниже
            } else {
                reloadCurrentProject();
            }
        } else {
            refreshProjectList();  // новый/удалённый файл в сайдбаре
        }
    });
}
```

### Поведение при конфликте правок

Если файл изменился снаружи пока в редакторе есть несохранённые изменения:

1. Показать баннер под тулбаром: `"Файл изменён снаружи"`
2. Кнопки: `[Перезагрузить из файла]` и `[Сохранить мои правки]`
3. Не делать автоматического merge — пользователь решает сам
4. `[Перезагрузить]` → GET /api/projects/:id, заменить содержимое редактора
5. `[Сохранить]` → PUT /api/projects/:id с текущим содержимым редактора

### Дополнительный эндпоинт

```
GET /api/info   — мета-информация о режиме работы сервера
```

```json
{
  "mode": "local",
  "local_dir": "/Users/me/notes/work",
  "extensions": [".md", ".txt"]
}
```

### Индикатор режима в UI

- Server mode: ничего не показываем (дефолт)
- Local mode: иконка папки + укороченный путь в шапке, например `📁 ~/notes/work`

---

## Backend (продолжение)

### API эндпоинты

#### Проекты

```
GET    /api/projects              — список всех проектов (имена .md файлов)
POST   /api/projects              — создать новый проект
GET    /api/projects/:id          — получить содержимое проекта (raw Markdown)
PUT    /api/projects/:id          — полностью заменить содержимое файла
DELETE /api/projects/:id          — удалить проект
```

#### Записи и парсинг

```
GET    /api/projects/:id/entries  — распарсить и вернуть задачи как JSON
GET    /api/projects/:id/render   — вернуть HTML-рендер Markdown (через goldmark)
POST   /api/projects/:id/entries  — добавить новую запись (append в файл)
```

#### Поиск

```
GET    /api/search?q=&project=    — полнотекстовый поиск по файлам
```

### Модели данных

```go
// model/project.go
type Project struct {
    ID        string    `json:"id"`         // slug из имени файла
    Name      string    `json:"name"`       // человекочитаемое имя
    UpdatedAt time.Time `json:"updated_at"`
    Size      int64     `json:"size"`       // байт
}

// model/entry.go
type Entry struct {
    ID       string   `json:"id"`       // строка-номер в файле (для позиционирования)
    Date     string   `json:"date"`     // из заголовка ## YYYY-MM-DD
    Text     string   `json:"text"`     // текст задачи без синтаксиса
    Status   string   `json:"status"`   // "open" | "done" | "paused"
    Tags     []string `json:"tags"`     // #tag
    Assignee string   `json:"assignee"` // @person (первый найденный)
    Priority string   `json:"priority"` // "high" | "med" | "low" | ""
    Note     string   `json:"note"`     // строка после > если есть
    Raw      string   `json:"raw"`      // исходная строка
}
```

### Парсер Markdown-лога (storage/parser.go)

Парсер работает построчно, не использует goldmark для парсинга задач — только для HTML-рендеринга.

```go
// Логика парсинга:
// 1. Строка начинается с "## " → новая дата-секция
// 2. Строка начинается с "- [ ]" / "- [x]" / "- [~]" → задача
// 3. Следующая строка начинается с "> " → заметка к предыдущей задаче
// 4. Всё остальное → свободный текст (игнорируется в /entries, сохраняется в файле)

func ParseLog(content string) ([]Entry, error)
func AppendEntry(content, date, text string) string  // добавляет в нужную дату-секцию
```

### Обработка ошибок

Все ошибки возвращаются в формате:
```json
{ "error": "описание ошибки" }
```

HTTP коды: 200, 201, 400, 404, 500. Не использовать другие без необходимости.

### Хранилище (storage/fs.go)

```go
// Операции с файлами
func ListProjects(dataDir string) ([]Project, error)
func ReadProject(dataDir, id string) (string, error)
func WriteProject(dataDir, id, content string) error
func DeleteProject(dataDir, id string) error

// ID проекта = имя файла без .md, slugified
// "My Project" → "my-project" → файл "my-project.md"
```

---

## Frontend

### Философия UI

- Редактор — первичен. При открытии проекта показывается raw Markdown в текстовом редакторе.
- Preview рядом (split-view) или по переключателю — рендеренный HTML.
- Никаких модалок для создания задачи — просто вводишь текст в редактор.
- Тёмная тема по умолчанию (кодерский инструмент).

### Раскладка (layout)

```
┌─────────────────────────────────────────────────────┐
│  EasyTracker          [+ New Project]  [Search...]  │
├───────────────┬─────────────────────────────────────┤
│               │                                     │
│  Projects     │   Editor          │   Preview       │
│  ─────────    │   (textarea)      │   (rendered MD) │
│  > project-1  │                   │                 │
│    project-2  │                   │                 │
│    project-3  │                   │                 │
│               │                   │                 │
│               │ [Save]  [Today ▾] │                 │
└───────────────┴───────────────────┴─────────────────┘
```

На мобильном — вкладки: Editor / Preview, список проектов через боковое меню.

### Функции интерфейса

1. **Список проектов** в сайдбаре, кликаем — загружаем в редактор
2. **Редактор** — обычный `<textarea>` с моноширным шрифтом и tab-indent
3. **Автосохранение** — debounce 1.5s после последнего изменения (PUT /api/projects/:id)
4. **Кнопка "Today"** — вставляет заголовок `## YYYY-MM-DD` с сегодняшней датой если его нет
5. **Preview-панель** — HTML из GET /api/projects/:id/render, обновляется при сохранении
6. **Поиск** — глобальный поиск через /api/search, показывает матчи с контекстом

### Горячие клавиши

```
Ctrl+S         — сохранить немедленно
Ctrl+T         — вставить заголовок сегодняшней даты
Ctrl+D         — вставить "- [ ] " (новая задача)
Ctrl+/         — переключить Editor/Preview
Ctrl+P         — фокус в поиск
```

### Цветовая схема (тёмная, основная)

```css
--bg-base:     #0f1117;   /* основной фон */
--bg-surface:  #1a1d27;   /* сайдбар, панели */
--bg-elevated: #252836;   /* редактор, карточки */
--border:      #2e3248;   /* разделители */
--text-primary:#e8eaf0;   /* основной текст */
--text-muted:  #6b7280;   /* вторичный текст */
--accent:      #7c6af7;   /* фиолетовый акцент (ссылки, активные элементы) */
--done:        #34d399;   /* зелёный — выполнено */
--paused:      #fbbf24;   /* жёлтый — отложено */
--open:        #e8eaf0;   /* белый — открыто */
--high:        #f87171;   /* красный — высокий приоритет */
```

Светлая тема — переключатель в шапке, переменные переопределяются через `[data-theme="light"]`.

### Markdown стили в Preview

Задачи рендерятся с кастомными стилями:
- `[x]` → зачёркнутый текст + зелёная галочка
- `[~]` → приглушённый цвет + иконка паузы
- `#tag` → пилюля с акцентным цветом
- `@person` → выделение другим цветом
- `!high` → красный бейдж

---

## Разработка

### Команды

```bash
# Запуск в режиме разработки
go run main.go

# Сборка бинаря
go build -o easytracker .

# Тесты
go test ./...

# Форматирование
gofmt -w .
```

### Добавление зависимостей

Перед добавлением новой зависимости — подумай дважды. Допустимые:
- `github.com/yuin/goldmark` — рендеринг Markdown в HTML
- `github.com/fsnotify/fsnotify` — файловый watcher для local mode
- `github.com/gorilla/mux` ИЛИ стандартный `net/http` (Go 1.22+ имеет паттерны в роутинге)

Не использовать ORM, не использовать тяжёлые фреймворки.

### Тесты

Покрывать тестами:
- `storage/parser.go` — парсинг всех форматов записей (таблица тест-кейсов)
- `storage/fs.go` — операции с файлами (используй `t.TempDir()`)
- Эндпоинты через `net/http/httptest`

### Ошибки которых надо избегать

- Не хранить состояние в памяти сервера (файловая система — единственный источник истины)
- Не делать конкурентную запись в один файл без блокировки (`sync.Mutex` per file или sequential writes)
- Не парсить Markdown через regexp для HTML — только через goldmark
- Не менять формат .md файлов так, чтобы они стали нечитаемы в обычном Markdown-редакторе

---

## Фазы реализации

### Фаза 1 — MVP (начинать здесь)

- [ ] `main.go` — HTTP сервер, раздача статики
- [ ] `storage/fs.go` — ListProjects, ReadProject, WriteProject, DeleteProject
- [ ] `handler/projects.go` — GET/POST/PUT/DELETE /api/projects и /api/projects/:id
- [ ] `web/index.html` + `web/style.css` — базовая раскладка
- [ ] `web/app.js` — список проектов, загрузка в редактор, автосохранение

### Фаза 2 — Парсинг и Preview

- [ ] `storage/parser.go` — парсинг задач из Markdown
- [ ] `handler/entries.go` — GET /api/projects/:id/entries и /render
- [ ] Preview-панель в UI с рендером
- [ ] Визуальные стили задач (статусы, теги, приоритеты)

### Фаза 3 — UX и поиск

- [ ] Горячие клавиши
- [ ] Кнопка "Today"
- [ ] GET /api/search + UI поиска
- [ ] Светлая тема
- [ ] Мобильная раскладка

### Фаза 4 — Local Mode

- [ ] `config/config.go` — парсинг флага `--local` и env `LOCAL_DIR`
- [ ] `storage/storage.go` — интерфейс `Storage` + `WatchEvent`
- [ ] Рефакторинг `storage/fs.go` под интерфейс
- [ ] `storage/watcher.go` — fsnotify с дебаунсом 300ms
- [ ] `handler/watch.go` — SSE эндпоинт `/api/watch`
- [ ] `GET /api/info` — возврат режима и пути
- [ ] Поддержка `.txt` расширения в парсере и сканере
- [ ] Live-reload в `app.js` через EventSource
- [ ] Баннер конфликта правок в UI
- [ ] Индикатор `📁 ~/notes/work` в шапке

### Фаза 5 — Полировка

- [ ] Иконки (SVG inline, без внешних библиотек)
- [ ] Анимации переходов (минимальные)
- [ ] Export проекта в .md (просто скачивание файла)
- [ ] Keyboard shortcuts cheatsheet (Ctrl+?)
