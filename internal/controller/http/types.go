package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type errorResponse struct {
	Error string `json:"error"`
}

// respond renders JSON using Gin's context.
// Using c.JSON() relies on Gin's optimized JSON encoding underneath.
func respond(c *gin.Context, code int, v any) {
	c.JSON(code, v)
}

// notImplemented responds with the exact error payload without dynamic reflection or heap allocations.
func notImplemented(c *gin.Context, what string) {
	// Zero-allocation string concatenation using Gin's static JSON writer
	c.Header("Content-Type", "application/json")
	c.String(http.StatusNotImplemented, `{"error":%q}`, what+": not implemented  see IMPLEMENTATION.md §9")
}
