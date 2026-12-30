package config

import (
	"os"
	"strings"
)

type Config struct {
	Version    string // из файла VERSION
	Host       string // адрес, на котором слушать; пусто = все интерфейсы
	Port       string
	DataDir    string
	LocalDir   string
	Extensions []string
	IsLocal    bool
}

func New(localDir string) *Config {
	cfg := &Config{
		Host:       os.Getenv("HOST"),
		Port:       getEnv("PORT", "8080"),
		DataDir:    getEnv("DATA_DIR", "./data"),
		Extensions: parseExtensions(getEnv("EXTENSIONS", ".md,.txt")),
	}

	// Local mode can be set via flag or env variable
	if localDir != "" {
		cfg.LocalDir = localDir
		cfg.IsLocal = true
	} else if envLocal := os.Getenv("LOCAL_DIR"); envLocal != "" {
		cfg.LocalDir = envLocal
		cfg.IsLocal = true
	}

	return cfg
}

func (c *Config) Mode() string {
	if c.IsLocal {
		return "local"
	}
	return "server"
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseExtensions(extensionsStr string) []string {
	parts := strings.Split(extensionsStr, ",")
	extensions := make([]string, 0, len(parts))

	for _, ext := range parts {
		ext = strings.TrimSpace(ext)
		if ext != "" {
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			extensions = append(extensions, ext)
		}
	}

	if len(extensions) == 0 {
		return []string{".md"}
	}

	return extensions
}
