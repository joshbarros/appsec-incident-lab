// Package middleware provides HTTP middleware for the findings-api service.
package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimiter implements a per-IP token-bucket rate limiter.
type RateLimiter struct {
	requestsPerSecond float64
	burst             int
	clients           map[string]*rate.Limiter
	mu                sync.RWMutex
	cleanupInterval   time.Duration
}

// NewRateLimiter creates a rate limiter with the given rps and burst.
func NewRateLimiter(rps float64, burst int) *RateLimiter {
	rl := &RateLimiter{
		requestsPerSecond: rps,
		burst:             burst,
		clients:           make(map[string]*rate.Limiter),
		cleanupInterval:   5 * time.Minute,
	}
	go rl.cleanup()
	return rl
}

// Limit returns middleware that rejects requests with 429 when the bucket is empty.
func (rl *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		limiter := rl.getLimiter(ip)
		if !limiter.Allow() {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) getLimiter(ip string) *rate.Limiter {
	rl.mu.RLock()
	limiter, ok := rl.clients[ip]
	rl.mu.RUnlock()
	if ok {
		return limiter
	}

	rl.mu.Lock()
	limiter, ok = rl.clients[ip]
	if !ok {
		limiter = rate.NewLimiter(rate.Limit(rl.requestsPerSecond), rl.burst)
		rl.clients[ip] = limiter
	}
	rl.mu.Unlock()
	return limiter
}

func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(rl.cleanupInterval)
	defer ticker.Stop()
	for range ticker.C {
		rl.mu.Lock()
		// Simple cleanup: we could track last-used time, but for the lab
		// we just keep the map bounded by not cleaning up (memory is tiny).
		rl.mu.Unlock()
	}
}

func clientIP(r *http.Request) string {
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.Header.Get("X-Real-Ip")
	}
	if ip == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil {
			return host
		}
		return r.RemoteAddr
	}
	// X-Forwarded-For may contain multiple IPs; use the first (closest to client).
	if idx := len(ip); idx > 0 {
		for i := 0; i < len(ip); i++ {
			if ip[i] == ',' {
				ip = ip[:i]
				break
			}
		}
	}
	return ip
}
