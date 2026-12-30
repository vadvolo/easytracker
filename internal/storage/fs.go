package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"easytracker/internal/config"
	"easytracker/internal/model"
)

type FileStorage struct {
	dataDir    string
	extensions []string
	watcher    *Watcher
	mutex      sync.RWMutex
}

func NewFileStorage(cfg *config.Config) (*FileStorage, error) {
	var dataDir string
	if cfg.IsLocal {
		dataDir = cfg.LocalDir
	} else {
		dataDir = cfg.DataDir
	}

	// Создаем директорию если её нет
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	fs := &FileStorage{
		dataDir:    dataDir,
		extensions: cfg.Extensions,
	}

	// Инициализируем watcher только в local mode
	if cfg.IsLocal {
		watcher, err := NewWatcher(dataDir, cfg.Extensions)
		if err != nil {
			return nil, fmt.Errorf("failed to create file watcher: %w", err)
		}
		fs.watcher = watcher
	}

	return fs, nil
}

func (fs *FileStorage) List() ([]model.Project, error) {
	fs.mutex.RLock()
	defer fs.mutex.RUnlock()

	projects := []model.Project{} // не nil: в JSON нужен [], а не null

	err := filepath.Walk(fs.dataDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		// Проверяем расширение файла
		ext := filepath.Ext(path)
		if !fs.hasExtension(ext) {
			return nil
		}

		// Получаем относительный путь
		relPath, err := filepath.Rel(fs.dataDir, path)
		if err != nil {
			return err
		}

		// Создаем ID проекта из пути файла
		id := fs.pathToID(relPath)
		if id == "" {
			return nil
		}

		// Создаем человекочитаемое имя
		name := fs.idToName(id)

		projects = append(projects, model.Project{
			ID:        id,
			Name:      name,
			UpdatedAt: info.ModTime(),
			Size:      info.Size(),
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	return projects, nil
}

func (fs *FileStorage) Read(id string) (string, error) {
	fs.mutex.RLock()
	defer fs.mutex.RUnlock()

	filePath := fs.idToPath(id)
	content, err := os.ReadFile(filePath)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("project not found: %s", id)
	}
	if err != nil {
		return "", err
	}

	return string(content), nil
}

func (fs *FileStorage) Write(id, content string) error {
	fs.mutex.Lock()
	defer fs.mutex.Unlock()

	filePath := fs.idToPath(id)

	// Создаем директорию если необходимо
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(filePath, []byte(content), 0644)
}

func (fs *FileStorage) Update(id string, fn func(content string) (string, error)) error {
	fs.mutex.Lock()
	defer fs.mutex.Unlock()

	filePath := fs.idToPath(id)
	content, err := os.ReadFile(filePath)
	if os.IsNotExist(err) {
		return fmt.Errorf("project not found: %s", id)
	}
	if err != nil {
		return err
	}

	updated, err := fn(string(content))
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, []byte(updated), 0644)
}

func (fs *FileStorage) Delete(id string) error {
	fs.mutex.Lock()
	defer fs.mutex.Unlock()

	filePath := fs.idToPath(id)
	err := os.Remove(filePath)
	if os.IsNotExist(err) {
		return fmt.Errorf("project not found: %s", id)
	}
	return err
}

func (fs *FileStorage) Watch() <-chan WatchEvent {
	if fs.watcher == nil {
		return nil
	}
	return fs.watcher.Events()
}

// Вспомогательные методы

func (fs *FileStorage) hasExtension(ext string) bool {
	for _, validExt := range fs.extensions {
		if ext == validExt {
			return true
		}
	}
	return false
}

func (fs *FileStorage) pathToID(relPath string) string {
	// Убираем расширение
	ext := filepath.Ext(relPath)
	nameWithoutExt := strings.TrimSuffix(relPath, ext)

	// Преобразуем слеши в дефисы для подпапок
	id := strings.ReplaceAll(nameWithoutExt, string(filepath.Separator), "-")

	// Slugify
	return slugify(id)
}

func (fs *FileStorage) idToPath(id string) string {
	// Находим файл с соответствующим ID
	var foundPath string

	filepath.Walk(fs.dataDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		ext := filepath.Ext(path)
		if !fs.hasExtension(ext) {
			return nil
		}

		relPath, err := filepath.Rel(fs.dataDir, path)
		if err != nil {
			return err
		}

		if fs.pathToID(relPath) == id {
			foundPath = path
			return filepath.SkipAll // Останавливаем поиск
		}

		return nil
	})

	// Если файл найден, возвращаем его путь
	if foundPath != "" {
		return foundPath
	}

	// Если файл не найден, создаем путь для нового файла с расширением .md
	return filepath.Join(fs.dataDir, id+".md")
}

func (fs *FileStorage) idToName(id string) string {
	// Заменяем дефисы на пробелы и делаем заглавными первые буквы
	words := strings.Split(id, "-")
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

var slugRegex = regexp.MustCompile(`[^a-z0-9-]`)

func slugify(s string) string {
	// Приводим к нижнему регистру
	s = strings.ToLower(s)
	// Заменяем пробелы на дефисы
	s = strings.ReplaceAll(s, " ", "-")
	// Убираем все кроме букв, цифр и дефисов
	s = slugRegex.ReplaceAllString(s, "")
	// Убираем множественные дефисы
	s = regexp.MustCompile(`-+`).ReplaceAllString(s, "-")
	// Убираем дефисы в начале и конце
	s = strings.Trim(s, "-")

	return s
}

// Slugify - публичная функция для создания slug из строки
func Slugify(s string) string {
	return slugify(s)
}
