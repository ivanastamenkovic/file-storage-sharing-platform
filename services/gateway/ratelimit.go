package main

import (
	"log"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

type rateCounter struct {
	count   int
	resetAt time.Time
}

type rateLimiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu          sync.Mutex
	counters    map[string]*rateCounter
	nextCleanup time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		limit:    limit,
		window:   window,
		now:      time.Now,
		counters: map[string]*rateCounter{},
	}
}

func (l *rateLimiter) allow(key string) (allowed, firstRejected bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if !now.Before(l.nextCleanup) {
		for k, c := range l.counters {
			if !now.Before(c.resetAt) {
				delete(l.counters, k)
			}
		}
		l.nextCleanup = now.Add(l.window)
	}

	c, ok := l.counters[key]
	if !ok || !now.Before(c.resetAt) {
		c = &rateCounter{resetAt: now.Add(l.window)}
		l.counters[key] = c
	}
	c.count++
	return c.count <= l.limit, c.count == l.limit+1, c.resetAt.Sub(now)
}

func (l *rateLimiter) accept(w http.ResponseWriter, r *http.Request, key string) bool {
	allowed, firstRejected, retryAfter := l.allow(key)
	if allowed {
		return true
	}
	if firstRejected {
		log.Printf("event=rate_limit_exceeded at=%s key=%q method=%s path=%q",
			time.Now().UTC().Format(time.RFC3339), key, r.Method, r.URL.Path)
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
	httpx.WriteJSON(w, http.StatusTooManyRequests, errorBody{
		Error:   "TOO_MANY_REQUESTS",
		Message: "Too many requests, please try again later",
	})
	return false
}

func (l *rateLimiter) limitByIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.accept(w, r, ipKey(r)) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ipKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "ip:" + host
}
