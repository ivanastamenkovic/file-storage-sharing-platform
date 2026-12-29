package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testLimiter(limit int) (*rateLimiter, *time.Time) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	limiter := newRateLimiter(limit, time.Minute)
	limiter.now = func() time.Time { return now }
	return limiter, &now
}

func TestRateLimitByIP(t *testing.T) {
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(previous)

	limiter, now := testLimiter(3)
	handler := limiter.limitByIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	send := func(addr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/users/login", nil)
		req.RemoteAddr = addr
		req.Header.Set("X-Forwarded-For", time.Now().String())
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	for i, port := range []string{"1", "2", "3"} {
		if rec := send("10.0.0.1:" + port); rec.Code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200", i+1, rec.Code)
		}
	}
	*now = now.Add(20 * time.Second)
	for range 3 {
		rec := send("10.0.0.1:4")
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "40" {
			t.Fatalf("got %d with Retry-After %q, want 429 with 40", rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if rec := send("10.0.0.2:1"); rec.Code != http.StatusOK {
		t.Errorf("another address: got %d, want 200", rec.Code)
	}
	if got := strings.Count(out.String(), "event=rate_limit_exceeded"); got != 1 {
		t.Errorf("got %d log entries, want 1", got)
	}

	*now = now.Add(40 * time.Second)
	if rec := send("10.0.0.1:5"); rec.Code != http.StatusOK {
		t.Errorf("after the window: got %d, want 200", rec.Code)
	}
}

func TestRateLimiterRemovesUnusedCounters(t *testing.T) {
	limiter, now := testLimiter(1)
	for _, key := range []string{"user:1", "user:2", "user:3"} {
		limiter.allow(key)
	}

	*now = now.Add(time.Minute)
	limiter.allow("user:4")

	if len(limiter.counters) != 1 {
		t.Errorf("got %d counters, want 1", len(limiter.counters))
	}
}

func TestRateLimiterWithParallelRequests(t *testing.T) {
	limiter, _ := testLimiter(50)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _, _ := limiter.allow("user:1"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := allowed.Load(); got != 50 {
		t.Errorf("got %d allowed requests, want 50", got)
	}
}
