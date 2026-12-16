package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

type ClaudeRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []Message `json:"messages"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ClaudeResponse struct {
	Content []ContentBlock `json:"content"`
	Role    string         `json:"role"`
}

type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type ChatRequest struct {
	Message     string `json:"message"`
	ProjectID   string `json:"project_id,omitempty"`
	Context     string `json:"context,omitempty"`
	RequestType string `json:"request_type"` // "requirements", "tasks", "general"
}

type ChatResponse struct {
	Response string `json:"response"`
	Error    string `json:"error,omitempty"`
}

func (h *Handler) ChatWithClaude(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.Message == "" {
		h.writeError(w, "Message is required", http.StatusBadRequest)
		return
	}

	// Проверяем наличие API ключа Claude
	apiKey := os.Getenv("CLAUDE_API_KEY")
	if apiKey == "" {
		response := ChatResponse{
			Response: `🔧 **Claude API не настроен**

Для использования AI-ассистента необходимо настроить интеграцию с Claude API:

1. Получите API ключ на https://console.anthropic.com
2. Установите переменную окружения:
   - **MacOS/Linux:** ` + "`export CLAUDE_API_KEY=your-api-key`" + `
   - **Windows:** ` + "`set CLAUDE_API_KEY=your-api-key`" + `
3. Перезапустите EasyTracker

После настройки вы сможете:
- Генерировать requirements для проектов
- Создавать структурированные задачи
- Получать помощь в планировании

*API ключ хранится только в переменной окружения и не передается никому кроме официального API Anthropic.*`,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
		return
	}

	// Строим контекст для Claude в зависимости от типа запроса
	systemPrompt := h.buildSystemPrompt(req.RequestType, req.Context, req.ProjectID)

	// Отправляем запрос к Claude API
	claudeResponse, err := h.callClaudeAPI(apiKey, systemPrompt, req.Message)
	if err != nil {
		response := ChatResponse{
			Error: fmt.Sprintf("Claude API error: %v", err),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	response := ChatResponse{
		Response: claudeResponse,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) buildSystemPrompt(requestType, context, projectID string) string {
	basePrompt := "You are an AI assistant helping with project management using EasyTracker - a Markdown-based task tracking tool."

	switch requestType {
	case "requirements":
		return basePrompt + `

Your task is to help write project requirements in clear, structured Markdown format. 

Format your response as:
## Requirements

### Functional Requirements
- Requirement 1: Clear description
- Requirement 2: Clear description

### Non-Functional Requirements  
- Performance: Description
- Security: Description
- Usability: Description

Be specific, actionable, and use proper Markdown formatting. Focus on clarity and completeness.

Current project context: ` + context

	case "tasks":
		return basePrompt + `

Your task is to help create tasks and task breakdowns in EasyTracker's Markdown format.

EasyTracker uses this format for tasks:
## YYYY-MM-DD

- [x] Completed task
- [ ] Open task #tag @assignee !priority
- [~] Paused task
  > Note about the task

Tags: #backend, #frontend, #testing, #docs
Assignees: @developer_name  
Priority: !high, !med, !low

Create tasks that are:
- Specific and actionable
- Properly tagged and categorized
- Have realistic time estimates
- Include notes when needed

Current project context: ` + context

	case "general":
		return basePrompt + `

You are helping with general project management questions related to EasyTracker. You can:
- Explain EasyTracker features and syntax
- Suggest project organization approaches
- Help with workflow optimization
- Answer questions about task management best practices

EasyTracker uses simple Markdown format with special syntax for tasks, priorities, assignments, and notes.

Current project context: ` + context

	default:
		return basePrompt + "\n\nHelp the user with their request related to project management and task tracking."
	}
}

func (h *Handler) callClaudeAPI(apiKey, systemPrompt, userMessage string) (string, error) {
	claudeReq := ClaudeRequest{
		Model:     "claude-3-haiku-20240307",
		MaxTokens: 1000,
		Messages: []Message{
			{
				Role:    "system",
				Content: systemPrompt,
			},
			{
				Role:    "user",
				Content: userMessage,
			},
		},
	}

	jsonData, err := json.Marshal(claudeReq)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", "https://api.anthropic.com/v1/messages", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		// Попытаемся распарсить ошибку как JSON
		var errorResp map[string]interface{}
		if err := json.Unmarshal(body, &errorResp); err == nil {
			if errorMsg, ok := errorResp["error"].(map[string]interface{}); ok {
				if message, ok := errorMsg["message"].(string); ok {
					return "", fmt.Errorf("Claude API error: %s", message)
				}
			}
		}
		return "", fmt.Errorf("Claude API returned status %d. Please check your API key and try again. Raw response: %s", resp.StatusCode, string(body))
	}

	var claudeResp ClaudeResponse
	if err := json.Unmarshal(body, &claudeResp); err != nil {
		return "", fmt.Errorf("Failed to parse Claude response: %v. Raw response: %s", err, string(body))
	}

	if len(claudeResp.Content) > 0 {
		return claudeResp.Content[0].Text, nil
	}

	return "No response from Claude", nil
}

func (h *Handler) GetProjectContext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	projectID := h.getProjectID(r)
	if projectID == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	// Читаем содержимое проекта
	content, err := h.storage.Read(projectID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to read project", http.StatusInternalServerError)
		}
		return
	}

	context := map[string]string{
		"content": content,
		"summary": h.generateProjectSummary(content),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(context)
}

func (h *Handler) generateProjectSummary(content string) string {
	lines := strings.Split(content, "\n")
	summary := ""

	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Добавляем заголовки в summary
		if strings.HasPrefix(line, "#") {
			summary += line + "\n"
		}
		// Добавляем задачи в summary
		if strings.Contains(line, "- [") {
			summary += line + "\n"
		}
	}

	if summary == "" {
		return "Empty project"
	}

	return summary
}

func (h *Handler) GetClaudeStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	apiKey := os.Getenv("CLAUDE_API_KEY")
	status := map[string]interface{}{
		"configured": apiKey != "",
		"status":     "disabled",
	}

	if apiKey != "" {
		status["status"] = "enabled"
		status["model"] = "claude-3-haiku-20240307"
	} else {
		status["setup_url"] = "https://console.anthropic.com"
		status["instructions"] = "Set CLAUDE_API_KEY environment variable"
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
