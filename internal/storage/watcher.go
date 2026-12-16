package storage

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

type Watcher struct {
	fsWatcher  *fsnotify.Watcher
	extensions []string
	events     chan WatchEvent
	debouncer  map[string]*time.Timer
	mutex      sync.Mutex
	done       chan struct{}
}

func NewWatcher(dir string, extensions []string) (*Watcher, error) {
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	watcher := &Watcher{
		fsWatcher:  fsWatcher,
		extensions: extensions,
		events:     make(chan WatchEvent, 100),
		debouncer:  make(map[string]*time.Timer),
		done:       make(chan struct{}),
	}

	// Добавляем директорию для наблюдения
	err = fsWatcher.Add(dir)
	if err != nil {
		fsWatcher.Close()
		return nil, err
	}

	go watcher.run(dir)

	return watcher, nil
}

func (w *Watcher) Events() <-chan WatchEvent {
	return w.events
}

func (w *Watcher) Close() {
	close(w.done)
	w.fsWatcher.Close()
	close(w.events)
}

func (w *Watcher) run(dataDir string) {
	for {
		select {
		case event, ok := <-w.fsWatcher.Events:
			if !ok {
				return
			}
			w.handleEvent(event, dataDir)

		case err, ok := <-w.fsWatcher.Errors:
			if !ok {
				return
			}
			// Логируем ошибку, но продолжаем работу
			_ = err

		case <-w.done:
			return
		}
	}
}

func (w *Watcher) handleEvent(event fsnotify.Event, dataDir string) {
	// Проверяем расширение файла
	ext := filepath.Ext(event.Name)
	if !w.hasExtension(ext) {
		return
	}

	// Получаем ID проекта
	relPath, err := filepath.Rel(dataDir, event.Name)
	if err != nil {
		return
	}

	projectID := w.pathToID(relPath)
	if projectID == "" {
		return
	}

	// Определяем тип операции
	var op string
	if event.Op&fsnotify.Write == fsnotify.Write {
		op = "write"
	} else if event.Op&fsnotify.Create == fsnotify.Create {
		op = "create"
	} else if event.Op&fsnotify.Remove == fsnotify.Remove {
		op = "delete"
	} else {
		return // Игнорируем другие операции
	}

	// Дебаунсим события - редакторы часто записывают файл несколькими операциями
	w.debounceEvent(projectID, op)
}

func (w *Watcher) debounceEvent(projectID, op string) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	key := projectID + ":" + op

	// Отменяем предыдущий таймер если есть
	if timer, exists := w.debouncer[key]; exists {
		timer.Stop()
	}

	// Создаем новый таймер
	w.debouncer[key] = time.AfterFunc(300*time.Millisecond, func() {
		w.mutex.Lock()
		delete(w.debouncer, key)
		w.mutex.Unlock()

		// Отправляем событие
		select {
		case w.events <- WatchEvent{
			ProjectID: projectID,
			Op:        op,
		}:
		default:
			// Канал заполнен, пропускаем событие
		}
	})
}

func (w *Watcher) hasExtension(ext string) bool {
	for _, validExt := range w.extensions {
		if ext == validExt {
			return true
		}
	}
	return false
}

func (w *Watcher) pathToID(relPath string) string {
	// Убираем расширение
	ext := filepath.Ext(relPath)
	nameWithoutExt := strings.TrimSuffix(relPath, ext)

	// Преобразуем слеши в дефисы для подпапок
	id := strings.ReplaceAll(nameWithoutExt, string(filepath.Separator), "-")

	// Slugify
	return slugify(id)
}
