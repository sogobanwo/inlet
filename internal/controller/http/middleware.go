package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// LoggingMiddleware emits one structured line per request using slog.
func LoggingMiddleware(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		// Execute downstream handlers and middleware
		c.Next()

		// Access status directly from Gin's custom response writer
		status := c.Writer.Status()
		reqID := c.Request.Context().Value(requestIDKey)

		l.Info("http",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"took", time.Since(start),
			"request_id", reqID,
		)
	}
}

// RecoverMiddleware converts panics into 500 responses.
func RecoverMiddleware(l *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				l.Error("panic recovered", "panic", rec, "path", c.Request.URL.Path)

				// Halt remaining execution and render standardized error response
				respond(c, http.StatusInternalServerError, errorResponse{Error: "internal error"})
				c.Abort()
			}
		}()

		c.Next()
	}
}

// RequestIDMiddleware attaches or propagates a unique Request ID on every incoming request.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.GetHeader("X-Request-ID")
		if reqID == "" {
			reqID = uuid.NewString()
		}
		c.Set("request_id", reqID)
		ctx := context.WithValue(c.Request.Context(), requestIDKey, reqID)
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Request-ID", reqID)
		c.Next()
	}
}
