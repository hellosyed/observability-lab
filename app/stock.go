package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func stockRoutes() http.Handler {
	mux := http.NewServeMux()
	handle(mux, "POST /reserve", reserve)
	mux.HandleFunc("GET /healthz", healthz)
	return mux
}

// reserve pretends to update a database. The query is only a pause.
func reserve(w http.ResponseWriter, r *http.Request) {
	var body reservation
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Items) == 0 {
		http.Error(w, "no items", http.StatusBadRequest)
		return
	}
	ctx, span := startSpan(r.Context(), "UPDATE stock", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	took, scanned := between(50*time.Millisecond, 70*time.Millisecond), len(body.Items)
	if hasFault(r, faultSlowQuery) && slices.Contains(body.Items, "tent") {
		took, scanned = between(650*time.Millisecond, 850*time.Millisecond), 1_200_000
	}
	time.Sleep(took)
	span.SetAttributes(
		attribute.String("db.system.name", "postgresql"),
		attribute.String("db.collection.name", "stock"),
		attribute.Int("db.rows_scanned", scanned),
	)
	if took > 500*time.Millisecond {
		slog.WarnContext(ctx, "slow query", "table", "stock", "rows_scanned", scanned, "ms", took.Milliseconds())
	}
	slog.InfoContext(ctx, "items reserved", "items", len(body.Items))
	w.WriteHeader(http.StatusOK)
}
