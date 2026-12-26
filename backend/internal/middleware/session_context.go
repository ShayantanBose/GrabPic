package middleware

import (
	"context"
	"net/http"
)

type ctxResponseWriter struct {
	http.ResponseWriter
	ctx context.Context
}

func (w *ctxResponseWriter) UnderlyingResponseWriter() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *ctxResponseWriter) RequestContext() context.Context {
	return w.ctx
}

func WithSessionContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrapped := &ctxResponseWriter{ResponseWriter: w, ctx: r.Context()}
		next.ServeHTTP(wrapped, r)
	})
}
