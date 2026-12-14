package core_logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type loggerContextKey struct{}

var key = loggerContextKey{}

type Logger struct {
	*zap.Logger

	file io.Closer
}

func NewLogger(config Config) (*Logger, error) {
	zapLvl := zap.NewAtomicLevel()

	if err := zapLvl.UnmarshalText([]byte(config.Level)); err != nil {
		return nil, fmt.Errorf("unmarshal log level: %w", err)
	}

	if config.Output == "" {
		config.Output = "both"
	}
	if config.Format == "" {
		config.Format = "console"
	}
	if config.MaxFileBytes == 0 {
		config.MaxFileBytes = 10 << 20
	}
	if config.BackupFiles == 0 {
		config.BackupFiles = 5
	}
	var sink io.Closer
	outputs := []zapcore.Core{}

	zapConfig := zap.NewDevelopmentEncoderConfig()
	zapConfig.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02T15:04:05.00000")

	var encoder zapcore.Encoder = zapcore.NewConsoleEncoder(zapConfig)
	if config.Format == "json" {
		zapConfig = zap.NewProductionEncoderConfig()
		zapConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		encoder = zapcore.NewJSONEncoder(zapConfig)
	}
	if config.Output == "both" || config.Output == "stdout" {
		outputs = append(outputs, zapcore.NewCore(encoder.Clone(), zapcore.AddSync(os.Stdout), zapLvl))
	}
	if config.Output == "both" || config.Output == "file" {
		if err := os.MkdirAll(config.Folder, 0700); err != nil {
			return nil, fmt.Errorf("mkdir log folder: %w", err)
		}
		writer, err := newRotatingWriter(filepath.Join(config.Folder, "application.log"), config.MaxFileBytes, config.BackupFiles)
		if err != nil {
			return nil, err
		}
		sink = writer
		outputs = append(outputs, zapcore.NewCore(encoder.Clone(), zapcore.AddSync(writer), zapLvl))
	}
	core := zapcore.NewTee(outputs...)

	zapLogger := zap.New(core, zap.AddCaller())

	log := &Logger{
		Logger: zapLogger,
		file:   sink,
	}
	slog.SetDefault(slog.New(&slogBridge{logger: zapLogger}))
	return log, nil
}

func (l *Logger) With(filed ...zap.Field) *Logger {
	return &Logger{
		Logger: l.Logger.With(filed...),
		file:   l.file,
	}
}

func (l *Logger) Close() {
	_ = l.Logger.Sync()
	if l.file == nil {
		return
	}
	if err := l.file.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to close application logger: %v\n", err)
	}
}

func ToContext(ctx context.Context, log *Logger) context.Context {
	return context.WithValue(ctx, key, log)
}

func FromContext(ctx context.Context) *Logger {
	log, ok := ctx.Value(key).(*Logger)

	if !ok {
		panic("no logger in context")
	}

	return log
}
