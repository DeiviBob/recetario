// Package log configura slog en JSON y agrega a cada registro el request id
// que viaja en el contexto.
package log

import (
	"context"
	"io"
	"log/slog"
)

type claveRequestID struct{}

// ConRequestID guarda el request id en el contexto.
func ConRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, claveRequestID{}, id)
}

// RequestID devuelve el request id del contexto, o "" si no hay.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(claveRequestID{}).(string)
	return id
}

// Nuevo crea un logger JSON. Los registros hechos con un contexto que tenga
// request id (logger.InfoContext(ctx, …)) lo incluyen como "request_id".
func Nuevo(w io.Writer, nivel slog.Level) *slog.Logger {
	return slog.New(conContexto{slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       nivel,
		ReplaceAttr: horaEnUTC,
	})})
}

// horaEnUTC emite la hora del registro en UTC (convención del proyecto: fechas en UTC).
func horaEnUTC(grupos []string, a slog.Attr) slog.Attr {
	if len(grupos) == 0 && a.Key == slog.TimeKey && a.Value.Kind() == slog.KindTime {
		a.Value = slog.TimeValue(a.Value.Time().UTC())
	}
	return a
}

type conContexto struct{ slog.Handler }

func (h conContexto) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h conContexto) WithAttrs(attrs []slog.Attr) slog.Handler {
	return conContexto{h.Handler.WithAttrs(attrs)}
}

func (h conContexto) WithGroup(nombre string) slog.Handler {
	return conContexto{h.Handler.WithGroup(nombre)}
}
