package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type lab struct {
	url          string
	reservations atomic.Int32
	spans        *tracetest.SpanRecorder
}

// newLab runs the three services in this process and records their spans.
func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{spans: tracetest.NewSpanRecorder()}
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(l.spans)))
	otel.SetTextMapPropagator(propagation.TraceContext{})

	routes := stockRoutes()
	stock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.reservations.Add(1)
		routes.ServeHTTP(w, r)
	}))
	t.Cleanup(stock.Close)
	payments := httptest.NewServer(paymentsRoutes())
	t.Cleanup(payments.Close)
	s := &shop{stockURL: stock.URL, paymentsURL: payments.URL, client: tracedClient()}
	front := httptest.NewServer(s.routes())
	t.Cleanup(front.Close)
	l.url = front.URL
	return l
}

type reply struct {
	status  int
	traceID string
	body    string
}

func (l *lab) do(t *testing.T, method, path, body string) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, l.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: res.StatusCode, traceID: res.Header.Get("X-Trace-Id"), body: string(b)}
}

func TestCheckout(t *testing.T) {
	const plain = `{"items": ["mug", "rope", "map"], "card": "visa"}`
	tests := []struct {
		name, fault, cart string
		status            int
		reservations      int32
	}{
		{"healthy", "", plain, http.StatusOK, 1},
		{"healthy with amex", "", `{"items": ["mug"], "card": "amex"}`, http.StatusOK, 1},
		{"expired certificate hits amex", faultExpiredCert, `{"items": ["mug"], "card": "amex"}`, http.StatusBadGateway, 1},
		{"expired certificate spares visa", faultExpiredCert, plain, http.StatusOK, 1},
		{"chatty shop calls once per item", faultChattyShop, plain, http.StatusOK, 3},
		{"empty cart", "", `{"items": [], "card": "visa"}`, http.StatusBadRequest, 0},
		{"not JSON", "", `mug`, http.StatusBadRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLab(t)
			if tt.fault != "" {
				if res := l.do(t, http.MethodPut, "/fault/"+tt.fault, ""); res.status != http.StatusOK {
					t.Fatalf("switching the fault on: %s", res.body)
				}
			}
			res := l.do(t, http.MethodPost, "/checkout", tt.cart)
			if res.status != tt.status {
				t.Errorf("status = %d (%s), want %d", res.status, res.body, tt.status)
			}
			if got := l.reservations.Load(); got != tt.reservations {
				t.Errorf("%d calls to stock, want %d", got, tt.reservations)
			}
		})
	}
}

func TestOneTraceAcrossServices(t *testing.T) {
	l := newLab(t)
	res := l.do(t, http.MethodPost, "/checkout", `{"items": ["mug"], "card": "visa"}`)
	id := res.traceID
	seen := map[string]bool{}
	for _, span := range l.spans.Ended() {
		if got := span.SpanContext().TraceID().String(); got != id {
			t.Errorf("span %q is in trace %s, want %s", span.Name(), got, id)
		}
		seen[span.Name()] = true
	}
	for _, name := range []string{"POST /reserve", "UPDATE stock", "POST /charge", "authorize card"} {
		if !seen[name] {
			t.Errorf("no span %q", name)
		}
	}
}

func TestSlowQuery(t *testing.T) {
	l := newLab(t)
	l.do(t, http.MethodPut, "/fault/"+faultSlowQuery, "")
	l.do(t, http.MethodPost, "/checkout", `{"items": ["tent"], "card": "visa"}`)
	for _, span := range l.spans.Ended() {
		if span.Name() == "UPDATE stock" {
			if took := span.EndTime().Sub(span.StartTime()).Milliseconds(); took < 650 {
				t.Errorf("the query took %d ms, want at least 650", took)
			}
			return
		}
	}
	t.Error("no query span")
}

func TestFaultSwitch(t *testing.T) {
	l := newLab(t)
	if res := l.do(t, http.MethodPut, "/fault/nonsense", ""); res.status != http.StatusNotFound {
		t.Errorf("unknown fault: status = %d, want 404", res.status)
	}
	answer := l.do(t, http.MethodPut, "/fault/random", "").body
	active := l.do(t, http.MethodGet, "/fault", "").body
	name, _, _ := strings.Cut(active, "\n")
	if faultCauses[name] == "" {
		t.Errorf("random switched on %q", name)
	}
	if strings.Contains(answer, name) {
		t.Errorf("the answer %q gives the fault away", answer)
	}
	l.do(t, http.MethodDelete, "/fault", "")
	if active = l.do(t, http.MethodGet, "/fault", "").body; !strings.HasPrefix(active, "No fault") {
		t.Errorf("after clearing: %q", active)
	}
}

func TestRandomCart(t *testing.T) {
	for range 200 {
		c := randomCart()
		seen := map[string]bool{}
		for _, item := range c.Items {
			seen[item] = true
		}
		if len(seen) != len(c.Items) || len(seen) < 10 || len(seen) > 14 {
			t.Fatalf("bad cart: %v", c.Items)
		}
	}
}
