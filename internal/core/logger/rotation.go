package core_logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type rotatingWriter struct {
	mu          sync.Mutex
	path        string
	limit, size int64
	keep        int
	file        *os.File
}

func newRotatingWriter(path string, limit int64, keep int) (*rotatingWriter, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &rotatingWriter{path: path, limit: limit, keep: keep, file: f, size: info.Size()}, nil
}
func (w *rotatingWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.size > 0 && w.size+int64(len(data)) > w.limit {
		if err := w.file.Close(); err != nil {
			return 0, err
		}
		for i := w.keep - 1; i >= 1; i-- {
			_ = os.Rename(fmt.Sprintf("%s.%d", w.path, i), fmt.Sprintf("%s.%d", w.path, i+1))
		}
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			return 0, err
		}
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			return 0, err
		}
		w.file = f
		w.size = 0
	}
	n, err := w.file.Write(data)
	w.size += int64(n)
	return n, err
}
func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// Keep domain handlers using slog in the same structured output as HTTP logs.
type slogBridge struct {
	logger *zap.Logger
	attrs  []slog.Attr
	group  string
}

func (h *slogBridge) Enabled(_ context.Context, level slog.Level) bool {
	return h.logger.Core().Enabled(zapcore.Level(level / 4))
}
func (h *slogBridge) Handle(_ context.Context, r slog.Record) error {
	fields := []zap.Field{}
	appendAttr := func(a slog.Attr) {
		key := a.Key
		if h.group != "" {
			key = h.group + "." + key
		}
		fields = append(fields, zap.Any(key, a.Value.Resolve().Any()))
	}
	for _, a := range h.attrs {
		appendAttr(a)
	}
	r.Attrs(func(a slog.Attr) bool { appendAttr(a); return true })
	h.logger.Log(zapcore.Level(r.Level/4), r.Message, fields...)
	return nil
}
func (h *slogBridge) WithAttrs(attrs []slog.Attr) slog.Handler {
	copy := *h
	copy.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &copy
}
func (h *slogBridge) WithGroup(name string) slog.Handler {
	copy := *h
	if copy.group != "" {
		copy.group += "."
	}
	copy.group += name
	return &copy
}
