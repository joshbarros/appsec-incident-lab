// Package middleware provides HTTP middleware for the findings-api service.
package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"github.com/appsec-incident-lab/findings-api/internal/domain"
)

// SSEHub manages Server-Sent Event clients.
type SSEHub struct {
	mu      sync.RWMutex
	clients map[chan *domain.Finding]struct{}
	log     *slog.Logger
}

// NewSSEHub creates a new SSE hub.
func NewSSEHub(log *slog.Logger) *SSEHub {
	return &SSEHub{
		clients: make(map[chan *domain.Finding]struct{}),
		log:     log,
	}
}

// Subscribe registers a new client and returns a channel.
func (h *SSEHub) Subscribe() chan *domain.Finding {
	ch := make(chan *domain.Finding, 10)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe removes a client.
func (h *SSEHub) Unsubscribe(ch chan *domain.Finding) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

// Broadcast sends a finding to all connected clients.
func (h *SSEHub) Broadcast(f *domain.Finding) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.clients {
		select {
		case ch <- f:
		default:
			// Channel full — drop to avoid blocking.
		}
	}
}

// Handler returns an HTTP handler for SSE connections.
func (h *SSEHub) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/findings/stream" {
			next.ServeHTTP(w, r)
			return
		}

		// SSE headers.
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		// Send initial connection event.
		_, _ = w.Write([]byte("event: connected\ndata: \"ok\"\n\n"))
		flusher.Flush()

		ch := h.Subscribe()
		defer h.Unsubscribe(ch)

		ctx := r.Context()
		for {
			select {
			case f, ok := <-ch:
				if !ok {
					return
				}
				data, err := json.Marshal(f)
				if err != nil {
					h.log.Warn("sse marshal failed", slog.String("error", err.Error()))
					continue
				}
				_, _ = w.Write([]byte("event: finding\ndata: " + string(data) + "\n\n"))
				flusher.Flush()
			case <-ctx.Done():
				return
			}
		}
	})
}
