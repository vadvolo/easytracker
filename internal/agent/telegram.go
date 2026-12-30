package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type telegram struct {
	url    string
	token  string
	client *http.Client
}

type tgUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgChat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type tgMessage struct {
	From          *tgUser    `json:"from"`
	Chat          tgChat     `json:"chat"`
	Date          int64      `json:"date"`
	Text          string     `json:"text"`
	Caption       string     `json:"caption"`
	ReplyTo       *tgMessage `json:"reply_to_message"`
	ForwardOrigin *struct {
		Date           int64   `json:"date"`
		SenderUser     *tgUser `json:"sender_user"`
		SenderUserName string  `json:"sender_user_name"`
		SenderChat     *tgChat `json:"sender_chat"`
		Chat           *tgChat `json:"chat"`
	} `json:"forward_origin"`
}

type tgUpdate struct {
	ID      int64      `json:"update_id"`
	Message *tgMessage `json:"message"`
}

func (m *tgMessage) body() string {
	if m.Text != "" {
		return m.Text
	}
	return m.Caption
}

func (u *tgUser) name() string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if u.Username != "" {
		name += " (@" + u.Username + ")"
	}
	return name
}

// forwardedFrom возвращает автора пересланного сообщения.
func (m *tgMessage) forwardedFrom() string {
	o := m.ForwardOrigin
	switch {
	case o == nil:
		return ""
	case o.SenderUser != nil:
		return o.SenderUser.name()
	case o.SenderUserName != "":
		return o.SenderUserName
	case o.SenderChat != nil:
		return o.SenderChat.Title
	case o.Chat != nil:
		return o.Chat.Title
	}
	return "unknown"
}

type tgError struct {
	Code        int
	Description string
}

func (e *tgError) Error() string { return fmt.Sprintf("telegram: %d %s", e.Code, e.Description) }

func (t *telegram) call(ctx context.Context, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url+"/bot"+t.token+"/"+method, bytes.NewReader(body))
		if err != nil {
			return errors.New("telegram: bad request URL")
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := t.client.Do(req)
		if err != nil {
			// url.Error содержит адрес с токеном — в лог он попасть не должен.
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return fmt.Errorf("telegram %s: %w", method, err)
		}
		var out struct {
			OK          bool            `json:"ok"`
			Result      json.RawMessage `json:"result"`
			ErrorCode   int             `json:"error_code"`
			Description string          `json:"description"`
			Parameters  struct {
				RetryAfter int `json:"retry_after"`
			} `json:"parameters"`
		}
		err = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("telegram %s: HTTP %d: %w", method, resp.StatusCode, err)
		}
		if out.OK {
			if result == nil {
				return nil
			}
			return json.Unmarshal(out.Result, result)
		}
		if ra := out.Parameters.RetryAfter; ra > 0 && ra <= 60 && attempt < 2 {
			if err := sleep(ctx, time.Duration(ra)*time.Second); err != nil {
				return err
			}
			continue
		}
		return &tgError{out.ErrorCode, out.Description}
	}
}

func (t *telegram) updates(ctx context.Context, offset int64, timeout int) ([]tgUpdate, error) {
	var ups []tgUpdate
	err := t.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": timeout, "allowed_updates": []string{"message"},
	}, &ups)
	return ups, err
}

func (t *telegram) send(ctx context.Context, chat int64, text string) error {
	for _, part := range splitText(text, 4000) {
		if err := t.call(ctx, "sendMessage", map[string]any{
			"chat_id": chat, "text": part, "link_preview_options": map[string]any{"is_disabled": true},
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

// splitText режет текст на части не длиннее limit кодовых единиц UTF-16
// (так длину считает Telegram), по возможности по границе строки.
func splitText(text string, limit int) []string {
	var parts []string
	for text = strings.TrimSpace(text); text != ""; text = strings.TrimSpace(text) {
		size, cut, newline := 0, len(text), 0
		for i, r := range text {
			if r == '\n' {
				newline = i
			}
			size++
			if r > 0xFFFF {
				size++
			}
			if size > limit {
				if cut = i; newline > 0 {
					cut = newline
				}
				break
			}
		}
		parts = append(parts, strings.TrimSpace(text[:cut]))
		text = text[cut:]
	}
	return parts
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
