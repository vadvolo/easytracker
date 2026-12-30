# EasyTracker

EasyTracker — минималистичный инструмент ведения задач и проектов в формате Markdown-лога. 

## Особенности

- **Markdown-формат**: Задачи хранятся в простых .md файлах
- **Два режима работы**: Server mode (собственные файлы) и Local mode (работа с существующими папками)
- **Live-reload**: В local mode изменения видны в реальном времени
- **Веб-интерфейс**: Удобный редактор с предпросмотром
- **Управление проектами**: Создание, редактирование и удаление проектов
- **Поиск**: Полнотекстовый поиск по всем проектам
- **Документация синтаксиса**: Встроенное руководство по синтаксису
- **Горячие клавиши**: Быстрое создание задач и навигация

## Формат задач

```markdown
## 2025-06-12

- [x] Выполненная задача
- [ ] Открытая задача #backend @john !high
- [~] Отложенная задача
  > Заметка к задаче
```

**Соглашения:**
- `[x]` — выполнено
- `[ ]` — открыто  
- `[~]` — отложено
- `#tag` — тег/категория
- `@person` — ответственный
- `!high/med/low` — приоритет
- `> текст` — заметка

### Номера задач

У каждого проекта есть ключ, а у задач — номера: `- [ ] SITE-12 Починить форму`.

- Задачи от бота, из API и MCP получают номер сразу. Написанные в редакторе — по `Ctrl+S` или кнопке Save (автосохранение номеров не выдаёт).
- Кнопка `🎫 ID` включает номера в существующем проекте: спрашивает ключ и нумерует все незакрытые задачи. Если первой задачу в такой проект добавит бот, ключ подберётся по имени проекта, а старые задачи останутся без номеров до первого `Ctrl+S`.
- Ключ и последний номер лежат в файле проекта: `<!-- tickets: SITE-12 -->`. В Preview эта строка не видна. Номера удалённых задач повторно не выдаются.
- Чтобы сменить ключ, замените его во всём файле: в этой строке и в задачах.
- Указывайте номер в ветке, коммите или PR — боту будет проще понять, к какой задаче относится работа.

## Установка и запуск

### Компиляция из исходников

```bash
git clone <repository>
cd easytracker
go build -o easytracker .
```

### Server Mode (по умолчанию)

```bash
./easytracker
# Сервер запустится на http://localhost:8080
# Файлы проектов сохраняются в ./data/
# Документация доступна по адресу http://localhost:8080/docs.html
```

### Local Mode

```bash
# Укажите существующую папку с .md/.txt файлами
./easytracker --local /Users/me/notes/work

# Или через переменную окружения
LOCAL_DIR=/Users/me/notes/work ./easytracker
```

## Конфигурация

Настройки через переменные окружения:

```bash
PORT=8080              # порт сервера
DATA_DIR=./data        # папка для файлов (server mode)
LOCAL_DIR=             # папка пользователя (local mode)
EXTENSIONS=.md,.txt    # поддерживаемые расширения

# Аутентификация (опционально)
AUTH_MODE=none         # none, basic, token, google
BASIC_USERNAME=admin   # для basic auth
BASIC_PASSWORD=secret  # для basic auth

# Google OAuth (если AUTH_MODE=google)
GOOGLE_CLIENT_ID=your-client-id
GOOGLE_CLIENT_SECRET=your-client-secret
GOOGLE_REDIRECT_URL=http://localhost:8080/api/auth/google/callback
```

## Аутентификация

EasyTracker поддерживает несколько режимов аутентификации:

### Без аутентификации (по умолчанию)
```bash
AUTH_MODE=none ./easytracker
```

### Basic Auth
```bash
AUTH_MODE=basic \
BASIC_USERNAME=admin \
BASIC_PASSWORD=secret \
./easytracker
```

### Token Auth
После входа через Basic Auth или Google OAuth, система генерирует токен доступа. Используйте его в заголовке:
```
Authorization: Bearer <token>
```

### Google OAuth
1. Создайте OAuth 2.0 клиент в [Google Cloud Console](https://console.cloud.google.com)
2. Добавьте redirect URI: `http://localhost:8080/api/auth/google/callback`
3. Запустите с параметрами:
```bash
AUTH_MODE=google \
GOOGLE_CLIENT_ID=your-id.apps.googleusercontent.com \
GOOGLE_CLIENT_SECRET=your-secret \
./easytracker
```

## Горячие клавиши

- `Ctrl+S` — сохранить и выдать номера новым задачам
- `Ctrl+T` — вставить заголовок сегодняшней даты
- `Ctrl+D` — создать новую задачу `- [ ] `
- `Ctrl+/` — переключить Editor/Preview
- `Ctrl+P` — фокус на поиск
- `Esc` — закрыть модалки/очистить поиск

## API

### Проекты
- `GET /api/projects` — список проектов
- `POST /api/projects` — создать проект
- `GET /api/projects/{id}` — содержимое проекта
- `PUT /api/projects/{id}` — обновить проект
- `DELETE /api/projects/{id}` — удалить проект

### Записи и рендеринг
- `GET /api/projects/{id}/entries` — парсинг задач в JSON
- `GET /api/projects/{id}/render` — HTML-рендер
- `POST /api/projects/{id}/entries` — добавить задачу, в ответе её номер

### Поиск и система
- `GET /api/search?q=запрос` — поиск по проектам
- `GET /api/info` — информация о режиме работы
- `GET /api/watch` — SSE поток (только local mode)

## Telegram-бот

Бот работает внутри сервера EasyTracker, отдельно запускать ничего не нужно.

- **Заводит задачи.** Перешлите ему сообщения (можно пачкой, с комментарием «это в проект сайт») — Claude выберет проект и добавит задачи. Если проект не подошёл, задача попадёт в `inbox`.
- **Меняет статусы.** «Форму починил», «отложи логотип», «верни как было».
- **Закрывает сделанное.** Раз в `REVIEW_INTERVAL` смотрит новые коммиты в `AGENT_REPOS`, закрывает выполненные ими задачи и сообщает об этом.
- **Следит за PR.** «Как там PR 12?» — ответит про ревью, CI и готовность к мержу. Вмерженные PR закрывают задачи, открытые попадают в дайджест.
- **Проверяет хосты.** «Что на сервере?», «проверь, что сайт поднялся, и закрой задачу». Проблемы на хостах попадают в дайджест.
- **Пишет дайджест.** Каждый день в `DIGEST_TIME`, либо сразу по команде `/digest`.

Настройка:

1. Создайте бота у [@BotFather](https://t.me/BotFather) и возьмите ключ на [platform.claude.com](https://platform.claude.com).
2. Запустите сервер:
   ```bash
   TELEGRAM_BOT_TOKEN=... CLAUDE_API_KEY=... TELEGRAM_ALLOWED_USERS=123456789 \
   AGENT_REPOS=site=/home/me/code/site ./easytracker
   ```
3. Не знаете свой id — запустите без `TELEGRAM_ALLOWED_USERS` и напишите боту, он ответит вашим id.

Остальные переменные — в `.env.example` (сам сервер файл `.env` не читает, переменные нужно экспортировать).

Что важно знать:

- Тексты сообщений и задач, а также описания коммитов отправляются в Claude API.
- Бот отвечает только в личном чате и только пользователям из списка. Удалять задачи и файлы он не умеет.
- `AGENT_REPOS` принимает путь к локальной копии (`git fetch` бот сам не делает) или `site=github:owner/repo` — тогда берётся основная ветка с GitHub. PR доступны только для `github:`. Для приватных репозиториев нужен `AGENT_GITHUB_TOKEN`: fine-grained токен с правами Read-only на Contents, Pull requests, Actions и Commit statuses.
- Служебное состояние и переписка за 48 часов лежат в `.easytracker/agent.json` рядом с проектами.
- Одновременно с одним токеном может работать только один сервер.

### Хосты

Файл `AGENT_HOSTS_FILE` (при деплое — секрет `AGENT_HOSTS`) описывает, куда бот может ходить и что там запускать:

```json
{
  "checks": {
    "errors": "journalctl -p err --since -1h -n 30 --no-pager"
  },
  "hosts": [
    { "name": "tracker", "description": "сервер, где работает сам бот" },
    {
      "name": "web",
      "ssh": "monitor@203.0.113.10",
      "port": 22,
      "description": "продакшен сайта",
      "project": "site",
      "checks": {
        "nginx": "systemctl status nginx --no-pager",
        "site": "curl -sS -o /dev/null -w '%{http_code}' https://example.com",
        "docker": ""
      }
    }
  ]
}
```

- Без `ssh` команды выполняются на машине с ботом.
- `checks` верхнего уровня есть у всех хостов. Кроме них у каждого хоста есть встроенные `load`, `disk`, `failed_services` и `docker`; пустая строка убирает проверку.
- **Бот запускает только эти команды.** Claude выбирает хост и название проверки, но придумать свою команду не может. Поэтому указывайте только команды, которые ничего не меняют.
- Вывод проверок отправляется в Claude API: не добавляйте команды, которые печатают секреты.
- Заведите на хостах отдельного пользователя без sudo и отдельный ключ. Ключ хоста запоминается при первом подключении.

## Деплой на свой сервер

Workflow `.github/workflows/deploy.yml` после каждого мержа в `main` (или по кнопке Run workflow) прогоняет тесты и ставит EasyTracker на Linux-сервер с systemd.

Секреты окружения `production` (Settings → Environments → production). `DEPLOY_HOST_IP`, `DEPLOY_USER` и `TELEGRAM_ALLOWED_USERS` можно задать и в Variables, остальное — только в Secrets:

| Секрет | Что это |
|---|---|
| `DEPLOY_HOST_IP` | адрес сервера |
| `DEPLOY_SSH_RSA` | приватный SSH-ключ без пароля |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USERS` | бот и id пользователей |
| `CLAUDE_TOKEN` | API-ключ Claude (`sk-ant-api…`) |
| `DEPLOY_USER` | необязательно: пользователь SSH, по умолчанию `root`; остальным нужен sudo без пароля |
| `DEPLOY_HOST_KEY` | рекомендуется: вывод `ssh-keyscan <адрес>`, сверенный с сервером |
| `AGENT_GITHUB_TOKEN` | необязательно: для приватных репозиториев |
| `AGENT_HOSTS` | необязательно: конфиг хостов, JSON целиком (см. «Хосты») |
| `AGENT_SSH_KEY` | необязательно: приватный ключ без пароля, с которым бот ходит на хосты |

Необязательные настройки (Variables того же окружения): `AGENT_REPOS`, `AGENT_TZ`, `DIGEST_TIME`, `REVIEW_INTERVAL`, `AGENT_MODEL`, `PORT`.

Настройки самого сервера лежат на нём в `/etc/easytracker/easytracker.env`, деплой их читает, но не меняет. Файл нужно создать до первого деплоя, без `AUTH_MODE` установка остановится:

```
AUTH_MODE=google
GOOGLE_CLIENT_ID=...
GOOGLE_CLIENT_SECRET=...
GOOGLE_REDIRECT_URL=https://tracker.example.com/api/auth/google/callback
GOOGLE_ALLOWED_EMAILS=you@example.com
DATA_DIR=/opt/easytracker/data
```

Сервис работает от имени владельца `DATA_DIR`. Без `DATA_DIR` проекты лежат в `/var/lib/easytracker` у отдельного пользователя. Приложение слушает только `127.0.0.1`: наружу его выводит nginx или Caddy, либо подключайтесь через туннель `ssh -L 8080:127.0.0.1:8080 user@<адрес>`.

Если новая версия не запустилась, деплой возвращает предыдущую (копия в `/opt/easytracker.previous`). Логи: `journalctl -u easytracker`.

## Local Mode

В local mode EasyTracker работает как тонкая прослойка между браузером и вашими файлами. Вы можете одновременно редактировать файлы в EasyTracker и в любом внешнем редакторе (VSCode, Obsidian, Vim) — изменения синхронизируются в реальном времени.

Поддерживаются файлы с расширениями `.md` и `.txt`.

## Архитектура

- **Backend**: Go с минимальными зависимостями
- **Frontend**: Vanilla JS + HTML/CSS
- **Хранилище**: Файловая система (один проект = один .md файл)
- **API**: REST JSON over HTTP
- **Markdown**: goldmark для HTML-рендеринга

## Разработка

```bash
# Запуск в development режиме
go run main.go

# Тесты
go test ./...

# Форматирование кода
gofmt -w .
```

Версия хранится в файле `VERSION`, вшивается в бинарник при сборке и показывается в шапке интерфейса и в `GET /api/info`. В каждом PR в `main` её нужно увеличить, это проверяет CI.

## Лицензия

MIT License
## MCP server

`cmd/easytracker-mcp` is a stdio [MCP](https://modelcontextprotocol.io) server (stdlib only) that talks to a running EasyTracker over REST.
Tools: `list_projects`, `get_project`, `get_entries`, `add_entry`, `update_project`, `create_project`, `search`.

```bash
go build -o easytracker-mcp ./cmd/easytracker-mcp
claude mcp add easytracker -e EASYTRACKER_URL=http://localhost:8080 -- $PWD/easytracker-mcp
```

Env: `EASYTRACKER_URL` (default `http://localhost:8080`), `EASYTRACKER_TOKEN` (Bearer) or `EASYTRACKER_USER`/`EASYTRACKER_PASSWORD` (Basic).
