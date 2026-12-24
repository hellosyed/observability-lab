package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type cart struct {
	Items []string `json:"items"`
	Card  string   `json:"card"`
}

type reservation struct {
	Items []string `json:"items"`
}

type charge struct {
	Card string `json:"card"`
}

type shop struct {
	stockURL, paymentsURL string
	client                *http.Client
	fault                 faultSwitch
}

func (s *shop) routes() http.Handler {
	mux := http.NewServeMux()
	handle(mux, "POST /checkout", s.checkout)
	mux.HandleFunc("GET /fault", s.fault.get)
	mux.HandleFunc("PUT /fault/{name}", s.fault.put)
	mux.HandleFunc("DELETE /fault", s.fault.clear)
	mux.HandleFunc("GET /healthz", healthz)
	return mux
}

func (s *shop) checkout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	span := trace.SpanFromContext(ctx)
	w.Header().Set("X-Trace-Id", span.SpanContext().TraceID().String())

	var c cart
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || len(c.Items) == 0 || c.Card == "" {
		http.Error(w, `send {"items": ["mug"], "card": "visa"}`, http.StatusBadRequest)
		return
	}
	span.SetAttributes(attribute.StringSlice("cart.products", c.Items), attribute.String("cart.card", c.Card))

	fault := s.fault.active()
	batches := [][]string{c.Items}
	if fault == faultChattyShop {
		batches = nil
		for _, item := range c.Items {
			batches = append(batches, []string{item})
		}
	}
	for _, items := range batches {
		if err := s.call(ctx, s.stockURL+"/reserve", fault, reservation{Items: items}); err != nil {
			s.fail(ctx, w, "stock", err)
			return
		}
	}
	if err := s.call(ctx, s.paymentsURL+"/charge", fault, charge{Card: c.Card}); err != nil {
		s.fail(ctx, w, "payments", err)
		return
	}
	slog.InfoContext(ctx, "checkout done", "items", len(c.Items))
	_, _ = fmt.Fprintln(w, "ok")
}

func (s *shop) fail(ctx context.Context, w http.ResponseWriter, service string, err error) {
	slog.ErrorContext(ctx, "checkout failed", "upstream", service, "error", err.Error())
	http.Error(w, "checkout failed", http.StatusBadGateway)
}

func (s *shop) call(ctx context.Context, url, fault string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if fault != "" {
		req.Header.Set(faultHeader, fault)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	return nil
}
