package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactingLogger(t *testing.T) {
	tests := []struct {
		name string
		log  func(l *slog.Logger)
		want string
	}{
		{"message", func(l *slog.Logger) { l.Info("bot123456:TESTTOKEN/getMe") }, "msg=botTOKEN/getMe"},
		{"string attr", func(l *slog.Logger) { l.Info("m", "url", "bot123456:TESTTOKEN/x") }, "url=botTOKEN/x"},
		{"error attr", func(l *slog.Logger) { l.Info("m", "error", errors.New("open /data/123456:TESTTOKEN/f")) }, `error="open /data/TOKEN/f"`},
		{"group attr", func(l *slog.Logger) { l.Info("m", slog.Group("req", "path", "123456:TESTTOKEN")) }, "req.path=TOKEN"},
		{"with attrs", func(l *slog.Logger) { l.With("token", "123456:TESTTOKEN").Info("m") }, "token=TOKEN"},
		{"with group", func(l *slog.Logger) { l.WithGroup("g").Info("m", "k", "123456:TESTTOKEN") }, "g.k=TOKEN"},
		{"other values kept", func(l *slog.Logger) { l.Info("m", "n", 42, "ok", true) }, "n=42 ok=true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupTestEnv(t)
			Config.Token = "123456:TESTTOKEN"
			var logs bytes.Buffer
			tt.log(newRedactingLogger(slog.NewTextHandler(&logs, nil)))
			if strings.Contains(logs.String(), "TESTTOKEN") || !strings.Contains(logs.String(), tt.want) {
				t.Errorf("logged %q, want %q and no token", logs.String(), tt.want)
			}
		})
	}
}

func TestRedactingLoggerEnabled(t *testing.T) {
	l := newRedactingLogger(slog.NewTextHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if l.Enabled(context.Background(), slog.LevelInfo) || !l.Enabled(context.Background(), slog.LevelError) {
		t.Error("Enabled does not follow the wrapped handler level")
	}
}
