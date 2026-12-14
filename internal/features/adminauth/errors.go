package adminauth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminapi"
	"github.com/jackc/pgx/v5/pgconn"
)

func loginStorageUnavailable(w http.ResponseWriter, r *http.Request, operation string, err error) {
	fields := []any{"operation", operation, "request_id", r.Header.Get("X-Request-ID")}
	var pgError *pgconn.PgError
	switch {
	case errors.As(err, &pgError):
		// Messages and details can contain query values. Keep only the stable code.
		fields = append(fields, "sqlstate", pgError.Code)
	case errors.Is(err, context.DeadlineExceeded):
		fields = append(fields, "reason", "deadline_exceeded")
	case errors.Is(err, context.Canceled):
		fields = append(fields, "reason", "request_canceled")
	default:
		fields = append(fields, "reason", "storage_error")
	}
	slog.ErrorContext(r.Context(), "authentication storage unavailable", fields...)
	adminapi.Error(w, http.StatusServiceUnavailable, "service unavailable")
}
