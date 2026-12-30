package main

import (
	"context"
	_ "embed"
	"flag"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strings"

	"easytracker/internal/agent"
	"easytracker/internal/auth"
	"easytracker/internal/config"
	"easytracker/internal/handler"
	"easytracker/internal/storage"
)

//go:embed VERSION
var version string

func main() {
	localDir := flag.String("local", "", "local directory path (enables local mode)")
	flag.Parse()

	cfg := config.New(*localDir)
	cfg.Version = strings.TrimSpace(version)

	// Initialize auth manager
	authConfig := auth.LoadConfigFromEnv()
	authManager := auth.NewManager(authConfig)

	log.Printf("Starting EasyTracker %s...", cfg.Version)
	log.Printf("Mode: %s", cfg.Mode())
	if cfg.IsLocal {
		log.Printf("Local directory: %s", cfg.LocalDir)
	} else {
		log.Printf("Data directory: %s", cfg.DataDir)
	}
	log.Printf("Port: %s", cfg.Port)
	log.Printf("Auth mode: %s", authConfig.Mode)

	storage, err := storage.NewFileStorage(cfg)
	if err != nil {
		log.Fatal("Failed to initialize storage:", err)
	}

	if agent.Enabled() {
		dir := cfg.DataDir
		if cfg.IsLocal {
			dir = cfg.LocalDir
		}
		agentConfig, err := agent.LoadConfigFromEnv(filepath.Join(dir, ".easytracker", "agent.json"))
		if err != nil {
			log.Fatal("Telegram bot: ", err)
		}
		bot, err := agent.New(agentConfig, storage)
		if err != nil {
			log.Fatal("Telegram bot: ", err)
		}
		go bot.Run(context.Background())
		log.Printf("Telegram bot: enabled")
	}

	handlers := handler.New(storage, cfg)
	authHandler := handler.NewAuthHandler(authManager)

	mux := http.NewServeMux()

	// Auth routes (public endpoints)
	mux.HandleFunc("/api/auth/login", authHandler.HandleLogin)
	mux.HandleFunc("/api/auth/logout", authHandler.HandleLogout)
	mux.HandleFunc("/api/auth/google/login", authHandler.HandleGoogleLogin)
	mux.HandleFunc("/api/auth/google/callback", authHandler.HandleGoogleCallback)
	mux.HandleFunc("/api/auth/info", authHandler.HandleAuthInfo)
	mux.HandleFunc("/api/auth/me", authHandler.HandleMe)

	// API routes
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handlers.GetInfo(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/projects", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handlers.ListProjects(w, r)
		case http.MethodPost:
			handlers.CreateProject(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/projects/", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/api/projects/"):]
		if id == "" {
			http.NotFound(w, r)
			return
		}

		// Parse route segments
		parts := strings.Split(id, "/")

		if len(parts) == 1 {
			// /api/projects/{id}
			switch r.Method {
			case http.MethodGet:
				handlers.GetProject(w, r)
			case http.MethodPut:
				handlers.UpdateProject(w, r)
			case http.MethodDelete:
				handlers.DeleteProject(w, r)
			default:
				http.NotFound(w, r)
			}
		} else if len(parts) == 2 {
			action := parts[1]
			switch action {
			case "entries":
				// /api/projects/{id}/entries
				switch r.Method {
				case http.MethodGet:
					handlers.GetProjectEntries(w, r)
				case http.MethodPost:
					handlers.AddProjectEntry(w, r)
				default:
					http.NotFound(w, r)
				}
			case "render":
				// /api/projects/{id}/render
				switch r.Method {
				case http.MethodGet, http.MethodPost:
					handlers.RenderProject(w, r)
				default:
					http.NotFound(w, r)
				}
			case "tasks":
				// /api/projects/{id}/tasks
				switch r.Method {
				case http.MethodGet:
					handlers.GetTasksView(w, r)
				default:
					http.NotFound(w, r)
				}
			case "requirements":
				// /api/projects/{id}/requirements
				switch r.Method {
				case http.MethodGet:
					handlers.GetRequirements(w, r)
				case http.MethodPut:
					handlers.UpdateRequirements(w, r)
				default:
					http.NotFound(w, r)
				}
			case "architecture":
				// /api/projects/{id}/architecture
				switch r.Method {
				case http.MethodGet:
					handlers.GetArchitecture(w, r)
				case http.MethodPut:
					handlers.UpdateArchitecture(w, r)
				default:
					http.NotFound(w, r)
				}
			case "context":
				// /api/projects/{id}/context
				switch r.Method {
				case http.MethodGet:
					handlers.GetProjectContext(w, r)
				default:
					http.NotFound(w, r)
				}
			default:
				http.NotFound(w, r)
			}
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handlers.Search(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/claude/chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handlers.ChatWithClaude(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/claude/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handlers.GetClaudeStatus(w, r)
		} else {
			http.NotFound(w, r)
		}
	})

	// Google Calendar integration (Task -> event). Guarded by auth middleware.
	mux.HandleFunc("/api/calendar/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			authHandler.CalendarStatus(w, r)
		} else {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/calendar/event", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			authHandler.CreateCalendarEvent(w, r)
		} else {
			http.NotFound(w, r)
		}
	})

	// Watch endpoint for local mode
	if cfg.IsLocal {
		mux.HandleFunc("/api/watch", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				handlers.Watch(w, r)
			} else {
				http.NotFound(w, r)
			}
		})
	}

	// Static files
	static := http.FileServer(http.Dir("web"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Браузер сверяется с сервером, иначе после обновления остаётся старый app.js.
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	})

	// Wrap with middleware
	// Apply auth middleware only if auth is enabled
	var finalHandler http.Handler = mux
	if authManager.IsEnabled() {
		finalHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Apply auth middleware to API routes only
			if strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/auth/") {
				authManager.Middleware(mux.ServeHTTP)(w, r)
			} else {
				mux.ServeHTTP(w, r)
			}
		})
	}
	finalHandler = handler.WithCORS(handler.WithLogging(finalHandler))

	server := &http.Server{
		Addr:    net.JoinHostPort(cfg.Host, cfg.Port),
		Handler: finalHandler,
	}

	log.Printf("Server listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Server failed:", err)
	}
}
