package service

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

func traceSpanFromContext(ctx context.Context) string {
	span := trace.SpanFromContext(ctx)
	sc := span.SpanContext()
	if sc.IsValid() {
		return sc.TraceID().String()
	}
	return ""
}

// otelTracer is a small helper that returns a tracer for the given name.
func otelTracer(name string) trace.Tracer {
	return otel.Tracer(name)
}
