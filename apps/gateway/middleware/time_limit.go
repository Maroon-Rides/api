package middleware

import (
	"net/http"
	"time"

	"github.com/bwees/gusset/web"
)

const RequestTimeLimit = 30 * time.Second

// TimeLimit closes the connection of a client that stops sending its request or reading its response, since the timeout of
// a gusset route cannot interrupt a blocked read or write. The upgrade to a WebSocket removes the limit.
type TimeLimit struct{}

func NewTimeLimit() *TimeLimit {
	return &TimeLimit{}
}

func (*TimeLimit) RegisterMiddleware(m *web.Middleware) {
	m.Use(LimitTime)
}

func LimitTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection := http.NewResponseController(w)
		end := time.Now().Add(RequestTimeLimit)
		_ = connection.SetReadDeadline(end)
		_ = connection.SetWriteDeadline(end)
		next.ServeHTTP(w, r)
	})
}
