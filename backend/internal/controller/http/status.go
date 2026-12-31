package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
)

type statusStore interface {
	ServiceStatus(ctx context.Context) (entity.ServiceStatus, error)
}

// serviceStatus answers 503 when a part of Inlet has stopped, so that any
// monitor can watch it. See .github/workflows/uptime.yml.
//
// @Summary      Service status
// @Description  Whether deposits, proofs and emails are keeping up. Public, no key needed.
// @Tags         status
// @Produce      json
// @Success      200 {object} entity.ServiceStatus
// @Failure      503 {object} entity.ServiceStatus
// @Router       /v1/status [get]
func serviceStatus(store statusStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		s, err := store.ServiceStatus(c.Request.Context())
		if err != nil {
			_ = c.Error(err)
		}
		code := http.StatusOK
		if err != nil || !s.Deposits || !s.Proofs || !s.Emails {
			code = http.StatusServiceUnavailable
		}
		respond(c, code, s)
	}
}
