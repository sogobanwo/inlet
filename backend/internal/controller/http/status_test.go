package http

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
)

type fakeStatus struct {
	s   entity.ServiceStatus
	err error
}

func (f fakeStatus) ServiceStatus(context.Context) (entity.ServiceStatus, error) { return f.s, f.err }

func TestServiceStatus(t *testing.T) {
	for _, tc := range []struct {
		store fakeStatus
		want  int
	}{
		{fakeStatus{s: entity.ServiceStatus{Deposits: true, Proofs: true, Emails: true}}, http.StatusOK},
		{fakeStatus{s: entity.ServiceStatus{Proofs: true, Emails: true}}, http.StatusServiceUnavailable},
		{fakeStatus{s: entity.ServiceStatus{Deposits: true, Proofs: true}}, http.StatusServiceUnavailable},
		{fakeStatus{err: errors.New("database is down")}, http.StatusServiceUnavailable},
	} {
		r := gin.New()
		r.GET("/v1/status", serviceStatus(tc.store))
		if got := send(r, "GET", "/v1/status", "", "1", "").Code; got != tc.want {
			t.Errorf("%+v: got %d, want %d", tc.store, got, tc.want)
		}
	}
}
