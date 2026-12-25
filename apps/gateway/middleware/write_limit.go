package middleware

import (
	"net/http"
	"time"

	"github.com/bwees/gusset/web"
)

const ResponseTimeLimit = 30 * time.Second

// WriteLimit closes the connection of a client that stops reading, since the timeout of a gusset route cannot interrupt a
// blocked write. The upgrade to a WebSocket removes the limit.
type WriteLimit struct{}

func NewWriteLimit() *WriteLimit {
	return &WriteLimit{}
}

func (*WriteLimit) RegisterMiddleware(m *web.Middleware) {
	m.Use(LimitWrites)
}

func LimitWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(ResponseTimeLimit))
		next.ServeHTTP(w, r)
	})
}
