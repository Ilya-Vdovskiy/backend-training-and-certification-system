package main

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"

	pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
	"golang.org/x/sys/unix"
)

func validProductionOrigins(raw string) bool {
	if raw == "" {
		return false
	}
	for _, value := range strings.Split(raw, ",") {
		u, err := url.Parse(strings.TrimSpace(value))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return false
		}
	}
	return true
}

func readiness(db pool.Pool, storagePath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), db.OpTimeout())
		defer cancel()
		const minimumSchemaVersion = 21
		var version int
		var dirty bool
		err := db.QueryRow(ctx, `SELECT version, dirty FROM public.schema_migrations`).Scan(&version, &dirty)
		info, storageErr := os.Stat(storagePath)
		if err != nil || dirty || version < minimumSchemaVersion || storageErr != nil || !info.IsDir() || unix.Access(storagePath, unix.R_OK|unix.W_OK|unix.X_OK) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
