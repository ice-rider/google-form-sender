package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/parser-app/cmd/form-sender"
	"github.com/parser-app/pkg/parser"
	"github.com/parser-app/pkg/types"
)

// SubmitRequest - структура запроса на отправку
type SubmitRequest struct {
	URL            string           `json:"url"`
	Title          string           `json:"title"`
	Questions      []types.Question `json:"questions"`
	NumSubmissions int              `json:"numSubmissions"`
	Preferences    []PrefItem       `json:"preferences"`
}

// PrefItem - элемент предпочтений (как в questionPreferences на фронте)
type PrefItem struct {
	Type        string    `json:"type"`
	Probabilities []float64 `json:"probabilities"`
}

// Session - сессия отправки с каналом для логов
type Session struct {
	ID       string
	LogChan  chan string
	DoneChan chan struct{}
	Success  int
	Fail     int
}

var (
	sessions      = make(map[string]*Session)
	sessionsMutex sync.RWMutex
)

// Run запускает HTTP-сервер
// staticHandler - обработчик для раздачи статики (создается в main.go)
func Run(port string, staticHandler http.Handler) error {
	mux := http.NewServeMux()

	// API эндпоинты
	mux.HandleFunc("/api/parse", handleParse)
	mux.HandleFunc("/api/submit", handleSubmit)
	mux.HandleFunc("/api/progress/", handleProgress)

	// Статика
	if staticHandler != nil {
		mux.Handle("/", staticHandler)
	}

	server := &http.Server{
		Addr:         port,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 5 * time.Minute, // Долгая отправка форм
	}

	log.Printf("🚀 Сервер запущен на http://localhost%s", port)
	return server.ListenAndServe()
}

// handleParse обрабатывает POST /api/parse
func handleParse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Неверный формат JSON", http.StatusBadRequest)
		return
	}

	if req.URL == "" {
		http.Error(w, "URL обязателен", http.StatusBadRequest)
		return
	}

	// Парсим форму
	form, err := parser.ParseGoogleForm(req.URL)
	if err != nil {
		log.Printf("Ошибка парсинга: %v", err)
		http.Error(w, "Ошибка парсинга формы: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Возвращаем config.json формат
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(form); err != nil {
		log.Printf("Ошибка кодирования ответа: %v", err)
	}
}

// handleSubmit обрабатывает POST /api/submit
func handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Неверный формат JSON", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	// Валидация
	if req.URL == "" {
		http.Error(w, "URL обязателен", http.StatusBadRequest)
		return
	}
	if req.NumSubmissions <= 0 {
		http.Error(w, "Количество отправок должно быть > 0", http.StatusBadRequest)
		return
	}

	// Создаем сессию
	sessionID := fmt.Sprintf("%d", time.Now().UnixNano())
	session := &Session{
		ID:       sessionID,
		LogChan:  make(chan string, 100),
		DoneChan: make(chan struct{}),
	}

	sessionsMutex.Lock()
	sessions[sessionID] = session
	sessionsMutex.Unlock()

	// Запускаем отправку в горутине
	go func() {
		defer close(session.DoneChan)
		defer close(session.LogChan)

		// Конвертируем PrefItem в types.QuestionPreference
		prefs := &types.UserPreferences{
			NumSubmissions: req.NumSubmissions,
			Preferences:    make([]types.QuestionPreference, len(req.Preferences)),
		}
		for i, p := range req.Preferences {
			prefs.Preferences[i] = types.QuestionPreference{
				Type:          p.Type,
				Probabilities: p.Probabilities,
			}
		}

		config := formsender.ConfigWithMeta{
			URL:       req.URL,
			Title:     req.Title,
			Questions: req.Questions,
		}

		session.LogChan <- fmt.Sprintf("Запущена отправка: %d форм", req.NumSubmissions)

		success, fail := formsender.RunWithProgress(config, prefs, func(msg string) {
			session.LogChan <- msg
		})

		session.Success = success
		session.Fail = fail
		session.LogChan <- fmt.Sprintf("DONE:%d|%d", success, fail)
	}()

	// Возвращаем sessionID
	w.Header().Set("Content-Type", "application/json")
	response := map[string]string{"sessionId": sessionID}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Ошибка кодирования ответа: %v", err)
	}
}

// handleProgress обрабатывает SSE /api/progress/{sessionId}
func handleProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionID := strings.TrimPrefix(r.URL.Path, "/api/progress/")
	if sessionID == "" {
		http.Error(w, "Session ID required", http.StatusBadRequest)
		return
	}

	sessionsMutex.RLock()
	session, exists := sessions[sessionID]
	sessionsMutex.RUnlock()

	if !exists {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	// SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Отправляем события
	for {
		select {
		case msg, ok := <-session.LogChan:
			if !ok {
				return
			}
			// Проверяем на DONE сообщение
			if len(msg) > 5 && msg[:5] == "DONE:" {
				fmt.Fprintf(w, "event: done\ndata: %s\n\n", msg[5:])
				flusher.Flush()
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()

		case <-session.DoneChan:
			return

		case <-r.Context().Done():
			return
		}
	}
}

// CleanupSessions удаляет старые сессии (можно запускать периодически)
func CleanupSessions() {
	sessionsMutex.Lock()
	defer sessionsMutex.Unlock()

	// Очищаем все завершенные сессии
	for id, s := range sessions {
		select {
		case <-s.DoneChan:
			delete(sessions, id)
			log.Printf("Очищена сессия %s", id)
		default:
			// Сессия еще активна
		}
	}
}

// StartCleanup запускает периодическую очистку сессий
func StartCleanup(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			CleanupSessions()
		}
	}()
}
