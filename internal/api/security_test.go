package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestLoginRateLimitIgnoresSpoofedForwardedFor(t *testing.T) {
	e := newTestEnv(t)
	for i := 0; i < 6; i++ {
		body := []byte(`{"username":"no-such-user","password":"wrong-password"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "10.0.0."+strconv.Itoa(i+1))
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		if i < 5 && w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, w.Code)
		}
		if i == 5 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt %d = %d, want 429", i+1, w.Code)
		}
	}
}

func TestOversizedRequestBodyRejected(t *testing.T) {
	e := newTestEnv(t)
	body := bytes.Repeat([]byte("a"), 2*1024*1024)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body = %d, want 413", w.Code)
	}
}
