package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const googleCalendarEventsURL = "https://www.googleapis.com/calendar/v3/calendars/primary/events"

// sessionToken returns the session token from the Bearer header or auth_token cookie.
func sessionToken(r *http.Request) string {
	if t := extractBearerToken(r); t != "" {
		return t
	}
	if c, err := r.Cookie("auth_token"); err == nil {
		return c.Value
	}
	return ""
}

// CalendarStatus reports whether a Google Calendar token is available for this session.
func (h *AuthHandler) CalendarStatus(w http.ResponseWriter, r *http.Request) {
	_, ok := h.authManager.GoogleTokenFor(sessionToken(r))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"available": ok})
}

type createEventRequest struct {
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Start       string `json:"start"`           // RFC3339, e.g. 2026-12-17T14:00:00+01:00
	DurationMin int    `json:"duration_min"`    // event length in minutes
}

type calendarEventPayload struct {
	Summary     string                  `json:"summary"`
	Description string                  `json:"description,omitempty"`
	Start       calendarEventTimeFields `json:"start"`
	End         calendarEventTimeFields `json:"end"`
}

type calendarEventTimeFields struct {
	DateTime string `json:"dateTime"`
}

// CreateCalendarEvent creates a Google Calendar event (a time-block) from a task.
func (h *AuthHandler) CreateCalendarEvent(w http.ResponseWriter, r *http.Request) {
	gToken, ok := h.authManager.GoogleTokenFor(sessionToken(r))
	if !ok {
		writeJSONError(w, "Google Calendar not authorized — sign in again to grant calendar access", http.StatusForbidden)
		return
	}

	var req createEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Summary == "" || req.Start == "" {
		writeJSONError(w, "summary and start are required", http.StatusBadRequest)
		return
	}
	if req.DurationMin <= 0 {
		req.DurationMin = 60
	}

	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil {
		writeJSONError(w, "start must be RFC3339 (e.g. 2026-12-17T14:00:00+01:00)", http.StatusBadRequest)
		return
	}
	end := start.Add(time.Duration(req.DurationMin) * time.Minute)

	payload := calendarEventPayload{
		Summary:     req.Summary,
		Description: req.Description,
		Start:       calendarEventTimeFields{DateTime: start.Format(time.RFC3339)},
		End:         calendarEventTimeFields{DateTime: end.Format(time.RFC3339)},
	}
	body, _ := json.Marshal(payload)

	gReq, _ := http.NewRequest(http.MethodPost, googleCalendarEventsURL, bytes.NewReader(body))
	gReq.Header.Set("Authorization", "Bearer "+gToken)
	gReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	gResp, err := client.Do(gReq)
	if err != nil {
		writeJSONError(w, "failed to reach Google Calendar", http.StatusBadGateway)
		return
	}
	defer gResp.Body.Close()

	respBody, _ := io.ReadAll(gResp.Body)
	if gResp.StatusCode < 200 || gResp.StatusCode >= 300 {
		writeJSONError(w, fmt.Sprintf("Google Calendar error (%d): %s", gResp.StatusCode, string(respBody)), http.StatusBadGateway)
		return
	}

	var created struct {
		ID       string `json:"id"`
		HtmlLink string `json:"htmlLink"`
	}
	json.Unmarshal(respBody, &created)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"id":        created.ID,
		"html_link": created.HtmlLink,
	})
}

func writeJSONError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}
