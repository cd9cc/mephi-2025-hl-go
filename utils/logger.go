package utils

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"go-microservice/models"
)

type AuditLogger struct {
	logger            *slog.Logger
	writeOperation    func(context.Context, models.UserOperation) error
	pendingOperations sync.WaitGroup
}

func NewAuditLogger(writeOperation func(context.Context, models.UserOperation) error) *AuditLogger {
	return &AuditLogger{
		logger:         slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})),
		writeOperation: writeOperation,
	}
}

func (l *AuditLogger) LogRequest(r *http.Request) {
	l.logger.InfoContext(r.Context(), "http request", "method", r.Method, "path", r.URL.Path)
}

func (l *AuditLogger) LogResponse(r *http.Request, status int, duration time.Duration, body string) {
	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", status),
		slog.Float64("duration_ms", float64(duration)/float64(time.Millisecond)),
	}
	if body != "" {
		attrs = append(attrs, slog.String("body", body))
	}
	l.logger.LogAttrs(r.Context(), slog.LevelInfo, "http response", attrs...)
}

func (l *AuditLogger) Log(action string, user models.User) {
	l.logOperation(action, user, time.Now().UTC())
}

func (l *AuditLogger) LogUserOperation(action string, user models.User) {
	operation := models.UserOperation{Action: action, UserID: user.ID, Timestamp: time.Now().UTC()}
	l.pendingOperations.Go(func() {
		l.logOperation(action, user, operation.Timestamp)
		if l.writeOperation == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := l.writeOperation(ctx, operation); err != nil {
			l.logger.Error("write S3 audit log", "action", action, "user_id", user.ID, "error", err)
		}
	})
}

func (l *AuditLogger) Wait() {
	l.pendingOperations.Wait()
}

func (l *AuditLogger) logOperation(action string, user models.User, timestamp time.Time) {
	l.logger.Info("user operation", "action", action, "user_id", user.ID, "name", user.Name, "email", user.Email, "time", timestamp)
}

func (l *AuditLogger) LogError(action string, err error) {
	l.logger.Error("user operation failed", "action", action, "error", err)
}
