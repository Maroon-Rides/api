package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/middleware"
)

type connection struct {
	*httptest.ResponseRecorder
	writeDeadline time.Time
}

func (c *connection) SetWriteDeadline(deadline time.Time) error {
	c.writeDeadline = deadline
	return nil
}

var _ = Describe("LimitWrites", Label("unit"), func() {
	It("sets the deadline of the response before the handler runs", func() {
		w := &connection{ResponseRecorder: httptest.NewRecorder()}
		var seen time.Time
		handler := middleware.LimitWrites(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { seen = w.writeDeadline }))

		handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/sync/stream", nil))

		Expect(seen).To(BeTemporally("~", time.Now().Add(middleware.ResponseTimeLimit), time.Second))
	})
})
