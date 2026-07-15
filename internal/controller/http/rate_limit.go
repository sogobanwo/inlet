package http

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// RateLimit is a fixed-window per-IP limiter (starter uses ulule/limiter;
// this keeps the same middleware slot with zero dependencies).
func RateLimit(perMinute int) func(http.Handler) http.Handler {
	type window struct {
		start time.Time
		count int
	}
	var (
		mu   sync.Mutex
		seen = map[string]*window{}
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			now := time.Now()
			mu.Lock()
			win, ok := seen[ip]
			if !ok || now.Sub(win.start) > time.Minute {
				win = &window{start: now}
				seen[ip] = win
			}
			win.count++
			over := win.count > perMinute
			mu.Unlock()
			if over {
				respond(w, http.StatusTooManyRequests, errorResponse{Error: "rate limit exceeded"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
