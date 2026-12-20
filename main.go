package main

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBodyBytes      = 1 << 20
	maxTitleLen       = 120
	defaultPort       = "8080"
	headerContentType = "Content-Type"
	errInvalidForm    = "invalid form data"
	errTaskNotFound   = "task not found"
)

//go:embed static/style.css
var staticFiles embed.FS

var indexTmpl = template.Must(template.New("index").Parse(indexHTML))

type task struct {
	ID    int
	Title string
	Done  bool
}

type pageData struct {
	Tasks []task
	Total int
	Open  int
	Done  int
}

type taskStore struct {
	mu     sync.Mutex
	nextID int
	tasks  []task
}

func newTaskStore() *taskStore {
	return &taskStore{
		nextID: 3,
		tasks: []task{
			{ID: 1, Title: "Verify 4-stage Go DevSecOps pipeline", Done: false},
			{ID: 2, Title: "Review SonarQube dashboard metrics", Done: false},
		},
	}
}

func (s *taskStore) add(title string) task {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := task{ID: s.nextID, Title: title}
	s.nextID++
	s.tasks = append([]task{t}, s.tasks...)
	return t
}

func (s *taskStore) toggle(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.tasks {
		if s.tasks[i].ID == id {
			s.tasks[i].Done = !s.tasks[i].Done
			return true
		}
	}
	return false
}

func (s *taskStore) remove(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.tasks {
		if s.tasks[i].ID == id {
			s.tasks = append(s.tasks[:i], s.tasks[i+1:]...)
			return true
		}
	}
	return false
}

func (s *taskStore) snapshot() pageData {
	s.mu.Lock()
	defer s.mu.Unlock()

	copied := make([]task, len(s.tasks))
	copy(copied, s.tasks)

	doneCount := 0
	for _, t := range copied {
		if t.Done {
			doneCount++
		}
	}
	return pageData{
		Tasks: copied,
		Total: len(copied),
		Open:  len(copied) - doneCount,
		Done:  doneCount,
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'none'; style-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func parseTaskID(w http.ResponseWriter, r *http.Request) (int, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, errInvalidForm, http.StatusBadRequest)
		return 0, false
	}
	id, err := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("id")))
	if err != nil || id <= 0 {
		http.Error(w, "invalid task id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func newMux(store *taskStore) *http.ServeMux {
	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.FileServer(http.FS(staticFiles)))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(headerContentType, "application/json")
		resp := map[string]string{"status": "ok", "service": "taskflow-go"}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			slog.Error("encode health response", "error", err)
		}
	})

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(headerContentType, "text/html; charset=utf-8")
		if err := indexTmpl.Execute(w, store.snapshot()); err != nil {
			slog.Error("render index template", "error", err)
		}
	})

	mux.HandleFunc("POST /tasks", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		if err := r.ParseForm(); err != nil {
			http.Error(w, errInvalidForm, http.StatusBadRequest)
			return
		}
		title := strings.TrimSpace(r.PostForm.Get("title"))
		if title == "" {
			http.Error(w, "title is required", http.StatusBadRequest)
			return
		}
		if len(title) > maxTitleLen {
			http.Error(w, "title too long", http.StatusBadRequest)
			return
		}
		store.add(title)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("POST /tasks/toggle", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseTaskID(w, r)
		if !ok {
			return
		}
		if !store.toggle(id) {
			http.Error(w, errTaskNotFound, http.StatusNotFound)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("POST /tasks/delete", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseTaskID(w, r)
		if !ok {
			return
		}
		if !store.remove(id) {
			http.Error(w, errTaskNotFound, http.StatusNotFound)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	return mux
}

func resolvePort(raw string) string {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n > 0 && n <= 65535 {
		return strconv.Itoa(n)
	}
	return defaultPort
}

func main() {
	port := resolvePort(os.Getenv("PORT"))
	store := newTaskStore()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           securityHeaders(newMux(store)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	slog.Info("taskflow-go listening", "port", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

const indexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>TaskFlow Go</title>
  <link rel="stylesheet" href="/static/style.css">
</head>
<body>
  <main class="container">
    <header class="header">
      <h1>TaskFlow Go</h1>
      <p class="subtitle">Zero-dependency Go web app built for DevSecOps verification</p>
    </header>

    <section class="stats" aria-label="Task summary">
      <div class="stat-card">
        <span class="stat-value">{{.Total}}</span>
        <span class="stat-label">Total</span>
      </div>
      <div class="stat-card">
        <span class="stat-value">{{.Open}}</span>
        <span class="stat-label">Open</span>
      </div>
      <div class="stat-card">
        <span class="stat-value">{{.Done}}</span>
        <span class="stat-label">Done</span>
      </div>
    </section>

    <form class="add-form" method="post" action="/tasks">
      <input type="text" name="title" maxlength="120" placeholder="Add a new task..." required>
      <button type="submit" class="btn-primary">Add Task</button>
    </form>

    <ul class="task-list">
      {{range .Tasks}}
      <li class="task-item{{if .Done}} done{{end}}">
        <span class="task-title">{{.Title}}</span>
        <div class="actions">
          <form method="post" action="/tasks/toggle">
            <input type="hidden" name="id" value="{{.ID}}">
            <button type="submit" class="btn-secondary">{{if .Done}}Reopen{{else}}Done{{end}}</button>
          </form>
          <form method="post" action="/tasks/delete">
            <input type="hidden" name="id" value="{{.ID}}">
            <button type="submit" class="btn-danger">Delete</button>
          </form>
        </div>
      </li>
      {{else}}
      <li class="empty">No tasks yet. Add one above to test persistence.</li>
      {{end}}
    </ul>
  </main>
</body>
</html>
`
