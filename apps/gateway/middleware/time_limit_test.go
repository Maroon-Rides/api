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
	readDeadline, writeDeadline time.Time
}

func (c *connection) SetReadDeadline(deadline time.Time) error {
	c.readDeadline = deadline
	return nil
}

func (c *connection) SetWriteDeadline(deadline time.Time) error {
	c.writeDeadline = deadline
	return nil
}

var _ = Describe("LimitTime", Label("unit"), func() {
	It("sets the deadlines of the connection before the handler runs", func() {
		w := &connection{ResponseRecorder: httptest.NewRecorder()}
		var read, write time.Time
		handler := middleware.LimitTime(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			read, write = w.readDeadline, w.writeDeadline
		}))

		handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/sync/stream", nil))

		limit := BeTemporally("~", time.Now().Add(middleware.RequestTimeLimit), time.Second)
		Expect(read).To(limit)
		Expect(write).To(limit)
	})
})
