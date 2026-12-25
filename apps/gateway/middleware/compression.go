package middleware

import (
	"net/http"

	"github.com/bwees/gusset/web"
	"github.com/klauspost/compress/gzhttp"
)

// Compression covers the sync stream, since gusset compresses only the JSON it writes itself.
type Compression struct{}

func NewCompression() *Compression {
	return &Compression{}
}

func (*Compression) RegisterMiddleware(m *web.Middleware) {
	m.Use(func(next http.Handler) http.Handler { return gzhttp.GzipHandler(next) })
}
