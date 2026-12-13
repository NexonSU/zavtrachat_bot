package main

import (
	"context"
	"fmt"
	"log/slog"
)

type tokenRedactingHandler struct {
	next slog.Handler
}

func newRedactingLogger(next slog.Handler) *slog.Logger {
	return slog.New(tokenRedactingHandler{next: next})
}

func (h tokenRedactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h tokenRedactingHandler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, redactToken(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redactAttr(a))
		return true
	})
	return h.next.Handle(ctx, out)
}

func (h tokenRedactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		redacted = append(redacted, redactAttr(a))
	}
	return tokenRedactingHandler{next: h.next.WithAttrs(redacted)}
}

func (h tokenRedactingHandler) WithGroup(name string) slog.Handler {
	return tokenRedactingHandler{next: h.next.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, redactToken(v.String()))
	case slog.KindGroup:
		group := v.Group()
		redacted := make([]slog.Attr, 0, len(group))
		for _, g := range group {
			redacted = append(redacted, redactAttr(g))
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(redacted...)}
	case slog.KindAny:
		text := fmt.Sprint(v.Any())
		if safe := redactToken(text); safe != text {
			return slog.String(a.Key, safe)
		}
	}
	return slog.Attr{Key: a.Key, Value: v}
}
