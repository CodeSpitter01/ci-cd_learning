package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestHandler() http.Handler {
	return securityHeaders(newMux(newTaskStore()))
}

func TestHealthEndpoint(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options DENY, got %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'none'") {
		t.Fatalf("expected strict CSP, got %q", got)
	}

	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode health json: %v", err)
	}
	if body["status"] != "ok" || body["service"] != "taskflow-go" {
		t.Fatalf("unexpected health body: %v", body)
	}
}

func TestIndexAndXSSEscaping(t *testing.T) {
	store := newTaskStore()
	store.add("<script>alert(1)</script>")
	h := securityHeaders(newMux(store))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	html := rec.Body.String()
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatal("raw script tag was not escaped")
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("expected escaped script text in output")
	}
}

func TestTaskLifecycle(t *testing.T) {
	h := newTestHandler()

	form := url.Values{"title": {"Ship Go app"}}
	addReq := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(form.Encode()))
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addRec := httptest.NewRecorder()
	h.ServeHTTP(addRec, addReq)
	if addRec.Code != http.StatusSeeOther {
		t.Fatalf("add expected 303, got %d", addRec.Code)
	}

	toggleForm := url.Values{"id": {"3"}}
	togReq := httptest.NewRequest(http.MethodPost, "/tasks/toggle", strings.NewReader(toggleForm.Encode()))
	togReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	togRec := httptest.NewRecorder()
	h.ServeHTTP(togRec, togReq)
	if togRec.Code != http.StatusSeeOther {
		t.Fatalf("toggle expected 303, got %d", togRec.Code)
	}

	delReq := httptest.NewRequest(http.MethodPost, "/tasks/delete", strings.NewReader(toggleForm.Encode()))
	delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusSeeOther {
		t.Fatalf("delete expected 303, got %d", delRec.Code)
	}
}

func TestValidationAndNotFound(t *testing.T) {
	h := newTestHandler()

	cases := []struct {
		name   string
		method string
		path   string
		form   url.Values
		want   int
	}{
		{"empty title", http.MethodPost, "/tasks", url.Values{"title": {"   "}}, http.StatusBadRequest},
		{"long title", http.MethodPost, "/tasks", url.Values{"title": {strings.Repeat("a", 121)}}, http.StatusBadRequest},
		{"invalid toggle id", http.MethodPost, "/tasks/toggle", url.Values{"id": {"abc"}}, http.StatusBadRequest},
		{"missing toggle id", http.MethodPost, "/tasks/toggle", url.Values{"id": {"999"}}, http.StatusNotFound},
		{"missing delete id", http.MethodPost, "/tasks/delete", url.Values{"id": {"999"}}, http.StatusNotFound},
		{"unknown route", http.MethodGet, "/does-not-exist", nil, http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body *strings.Reader
			if tc.form != nil {
				body = strings.NewReader(tc.form.Encode())
			} else {
				body = strings.NewReader("")
			}
			req := httptest.NewRequest(tc.method, tc.path, body)
			if tc.form != nil {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, rec.Code)
			}
		})
	}
}

func TestStaticCSS(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/static/style.css", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "--primary") {
		t.Fatalf("expected embedded CSS, got status %d", rec.Code)
	}
}

func TestResolvePort(t *testing.T) {
	if got := resolvePort(""); got != "8080" {
		t.Fatalf("expected 8080, got %s", got)
	}
	if got := resolvePort("9090"); got != "9090" {
		t.Fatalf("expected 9090, got %s", got)
	}
	if got := resolvePort("invalid"); got != "8080" {
		t.Fatalf("expected fallback 8080, got %s", got)
	}
	if got := resolvePort("70000"); got != "8080" {
		t.Fatalf("expected fallback 8080, got %s", got)
	}
}
