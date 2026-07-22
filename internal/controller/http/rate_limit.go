package http

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimitMiddleware is a fixed-window per-IP limiter converted for Gin context execution.
func RateLimitMiddleware(perMinute int) gin.HandlerFunc {
	type window struct {
		start time.Time
		count int
	}
	var (
		mu   sync.Mutex
		seen = map[string]*window{}
	)

	// Periodically clean up expired entries every 5 minutes to prevent memory leaks in production
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		for range ticker.C {
			now := time.Now()
			mu.Lock()
			for ip, win := range seen {
				if now.Sub(win.start) > time.Minute {
					delete(seen, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(c *gin.Context) {
		ip, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			ip = c.Request.RemoteAddr
		}

		now := time.Now()
		mu.Lock()
		win, ok := seen[ip]
		if !ok || now.Sub(win.start) > time.Minute {
			win = &window{start: now, count: 0}
			seen[ip] = win
		}
		win.count++
		over := win.count > perMinute
		mu.Unlock()

		if over {
			respond(c, http.StatusTooManyRequests, errorResponse{Error: "rate limit exceeded"})
			c.Abort() // Halts execution of remaining middleware/handlers in the chain
			return
		}

		c.Next()
	}
}
