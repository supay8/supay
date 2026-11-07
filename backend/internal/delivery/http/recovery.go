package http

import (
	"fmt"
	"github.com/go-chi/chi/v5/middleware"
	"log/slog"
	"net/http"
)

// RecoverErrors uses the same JSON contract as ordinary failures. Panic values
// can contain credentials, so only their type is recorded.
func RecoverErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if value := recover(); value != nil {
				if value == http.ErrAbortHandler {
					panic(value)
				}
				slog.Error("request panic", "request_id", w.Header().Get("X-Request-ID"), "panic_type", fmt.Sprintf("%T", value))
				if writer.Status() == 0 {
					RespondError(writer, fmt.Errorf("request panic (%T)", value))
				}
			}
		}()
		next.ServeHTTP(writer, r)
	})
}
