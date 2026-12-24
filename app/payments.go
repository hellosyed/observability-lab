package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func paymentsRoutes() http.Handler {
	mux := http.NewServeMux()
	handle(mux, "POST /charge", chargeCard)
	mux.HandleFunc("GET /healthz", healthz)
	return mux
}

// chargeCard pretends to call a card network. The call is only a pause.
func chargeCard(w http.ResponseWriter, r *http.Request) {
	var body charge
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Card == "" {
		http.Error(w, "no card", http.StatusBadRequest)
		return
	}
	ctx, span := startSpan(r.Context(), "authorize card", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	span.SetAttributes(attribute.String("card.network", body.Card))

	time.Sleep(between(20*time.Millisecond, 40*time.Millisecond))
	if hasFault(r, faultExpiredCert) && body.Card == "amex" {
		err := errors.New("tls: certificate has expired")
		failSpan(span, err)
		slog.ErrorContext(ctx, "charge failed", "card_network", body.Card, "error", err.Error())
		http.Error(w, "charge failed", http.StatusBadGateway)
		return
	}
	slog.InfoContext(ctx, "card charged", "card_network", body.Card)
	w.WriteHeader(http.StatusOK)
}

func between(low, high time.Duration) time.Duration {
	return low + rand.N(high-low)
}
