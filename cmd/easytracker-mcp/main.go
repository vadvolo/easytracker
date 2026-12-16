// easytracker-mcp is a stdio MCP server that exposes the EasyTracker REST API
// as tools. It has no dependencies beyond the Go standard library.
//
// Env:
//
//	EASYTRACKER_URL    base URL of the server (default http://localhost:8080)
//	EASYTRACKER_TOKEN  optional Bearer token
//	EASYTRACKER_USER / EASYTRACKER_PASSWORD  optional Basic auth
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(required []string, props map[string]any) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var tools = []tool{
	{"list_projects", "List all EasyTracker projects.", schema(nil, map[string]any{})},
	{"get_project", "Get the raw Markdown content of a project.", schema([]string{"id"}, map[string]any{"id": str("Project ID (slug)")})},
	{"get_entries", "Get parsed tasks (status, tags, assignee, priority, notes) of a project as JSON.", schema([]string{"id"}, map[string]any{"id": str("Project ID (slug)")})},
	{"add_entry", "Append a task to a project under a date section (default: today). Pass the text WITHOUT the '- [ ]' prefix (the server adds it), e.g. 'Fix bug #backend @ivan !high'.", schema([]string{"id", "text"}, map[string]any{
		"id": str("Project ID (slug)"), "text": str("Entry text"), "date": str("Date section YYYY-MM-DD (optional)")})},
	{"update_project", "Replace the whole Markdown content of a project. Destructive: read the project first and send the full new content.", schema([]string{"id", "content"}, map[string]any{
		"id": str("Project ID (slug)"), "content": str("Full new Markdown content")})},
	{"create_project", "Create a new project.", schema([]string{"name"}, map[string]any{"name": str("Project name")})},
	{"search", "Full-text search across projects.", schema([]string{"q"}, map[string]any{
		"q": str("Query"), "project": str("Limit to project ID (optional)")})},
}

var (
	baseURL = strings.TrimRight(envOr("EASYTRACKER_URL", "http://localhost:8080"), "/")
	client  = &http.Client{Timeout: 30 * time.Second}
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func call(method, path string, body any) (string, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, rd)
	if err != nil {
		return "", err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if t := os.Getenv("EASYTRACKER_TOKEN"); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	} else if u := os.Getenv("EASYTRACKER_USER"); u != "" {
		req.SetBasicAuth(u, os.Getenv("EASYTRACKER_PASSWORD"))
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func runTool(name string, a map[string]string) (string, error) {
	pid := url.PathEscape(a["id"])
	switch name {
	case "list_projects":
		return call("GET", "/api/projects", nil)
	case "get_project":
		return call("GET", "/api/projects/"+pid, nil)
	case "get_entries":
		return call("GET", "/api/projects/"+pid+"/entries", nil)
	case "add_entry":
		b := map[string]string{"text": a["text"]}
		if a["date"] != "" {
			b["date"] = a["date"]
		}
		return call("POST", "/api/projects/"+pid+"/entries", b)
	case "update_project":
		return call("PUT", "/api/projects/"+pid, map[string]string{"content": a["content"]})
	case "create_project":
		return call("POST", "/api/projects", map[string]string{"name": a["name"]})
	case "search":
		q := url.Values{"q": {a["q"]}}
		if a["project"] != "" {
			q.Set("project", a["project"])
		}
		return call("GET", "/api/search?"+q.Encode(), nil)
	}
	return "", fmt.Errorf("unknown tool %q", name)
}

func handle(r request) *response {
	ok := func(res any) *response { return &response{JSONRPC: "2.0", ID: r.ID, Result: res} }
	switch r.Method {
	case "initialize":
		return ok(map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "easytracker", "version": "0.1.0"},
		})
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		return ok(map[string]any{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(r.Params, &p); err != nil {
			return &response{JSONRPC: "2.0", ID: r.ID, Error: &rpcError{-32602, "invalid params"}}
		}
		args := map[string]string{}
		for k, v := range p.Arguments {
			if s, isStr := v.(string); isStr {
				args[k] = s
			}
		}
		text, err := runTool(p.Name, args)
		if err != nil {
			return ok(map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": err.Error()}}})
		}
		return ok(map[string]any{"content": []map[string]string{{"type": "text", "text": text}}})
	}
	if r.ID == nil { // notification
		return nil
	}
	return &response{JSONRPC: "2.0", ID: r.ID, Error: &rpcError{-32601, "method not found"}}
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var r request
		if err := json.Unmarshal(line, &r); err != nil {
			enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if resp := handle(r); resp != nil {
			enc.Encode(resp)
		}
	}
}
