package orders_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/devops-academy/go-service/internal/middleware"
	"github.com/devops-academy/go-service/internal/orders"
	"github.com/devops-academy/go-service/internal/version"
)

func newTestServer() (*httptest.Server, *atomic.Bool) {
	ready := &atomic.Bool{}
	ready.Store(true)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	build := version.Info{Version: "0.1.0-test", Commit: "abc1234", BuildDate: "2026-01-01T00:00:00Z"}
	h := orders.NewHandler(orders.NewStore(), ready, "order-service", build)
	srv := httptest.NewServer(middleware.Chain(logger, h.Routes()))
	return srv, ready
}

func TestHealthzAndReadyz(t *testing.T) {
	srv, ready := newTestServer()
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID header")
	}

	var health map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if health["version"] != "0.1.0-test" || health["commit"] != "abc1234" {
		t.Fatalf("unexpected health payload: %+v", health)
	}

	respReady, err := http.Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	respReady.Body.Close()
	if respReady.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when ready, got %d", respReady.StatusCode)
	}

	// Simulate graceful shutdown draining
	ready.Store(false)
	respDrain, err := http.Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz while draining: %v", err)
	}
	respDrain.Body.Close()
	if respDrain.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when draining, got %d", respDrain.StatusCode)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	srv, _ := newTestServer()
	defer srv.Close()

	r1, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	r1.Body.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read /metrics: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "http_requests_total") || !strings.Contains(text, "http_requests_in_flight") {
		t.Fatal("expected custom HTTP metrics in /metrics output")
	}
}

func TestOrderCRUDLifecycle(t *testing.T) {
	srv, _ := newTestServer()
	defer srv.Close()

	payload := `{"item":"mechanical-keyboard","quantity":2,"price_cents":12500,"currency":"usd"}`
	resp, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("POST /api/v1/orders: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	var created orders.Order
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created order: %v", err)
	}
	if created.ID == "" || created.Currency != "USD" {
		t.Fatalf("unexpected created order: %+v", created)
	}

	// Create second order to verify deterministic sorting
	resp2, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(`{"item":"mouse","quantity":1,"price_cents":4500,"currency":"EUR"}`))
	if err != nil {
		t.Fatalf("POST second order: %v", err)
	}
	resp2.Body.Close()

	// Get by ID
	getResp, err := http.Get(srv.URL + "/api/v1/orders/" + created.ID)
	if err != nil {
		t.Fatalf("GET /api/v1/orders/%s: %v", created.ID, err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", getResp.StatusCode)
	}

	// List
	listResp, err := http.Get(srv.URL + "/api/v1/orders")
	if err != nil {
		t.Fatalf("GET /api/v1/orders: %v", err)
	}
	defer listResp.Body.Close()
	var listBody struct {
		Orders []orders.Order `json:"orders"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Orders) != 2 || listBody.Orders[0].ID > listBody.Orders[1].ID {
		t.Fatalf("expected 2 deterministically sorted orders, got %+v", listBody.Orders)
	}

	// Delete
	req, err := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/orders/"+created.ID, nil)
	if err != nil {
		t.Fatalf("new DELETE request: %v", err)
	}
	delResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE /api/v1/orders/%s: %v", created.ID, err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", delResp.StatusCode)
	}

	// Verify 404 after delete
	missingResp, err := http.Get(srv.URL + "/api/v1/orders/" + created.ID)
	if err != nil {
		t.Fatalf("GET deleted order: %v", err)
	}
	missingResp.Body.Close()
	if missingResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", missingResp.StatusCode)
	}
}

func TestCreateOrderValidationAndLimits(t *testing.T) {
	srv, _ := newTestServer()
	defer srv.Close()

	// Wrong Content-Type -> 415
	respCT, err := http.Post(srv.URL+"/api/v1/orders", "text/plain", strings.NewReader(`{"item":"mouse","quantity":1,"price_cents":100,"currency":"USD"}`))
	if err != nil {
		t.Fatalf("POST text/plain: %v", err)
	}
	respCT.Body.Close()
	if respCT.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for text/plain, got %d", respCT.StatusCode)
	}

	// Oversized body -> 413
	huge := `{"item":"` + strings.Repeat("a", 70*1024) + `","quantity":1,"price_cents":100,"currency":"USD"}`
	respHuge, err := http.Post(srv.URL+"/api/v1/orders", "application/json", strings.NewReader(huge))
	if err != nil {
		t.Fatalf("POST oversized: %v", err)
	}
	respHuge.Body.Close()
	if respHuge.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized body, got %d", respHuge.StatusCode)
	}

	cases := []struct {
		name string
		body string
	}{
		{"empty item", `{"item":"   ","quantity":1,"price_cents":100,"currency":"USD"}`},
		{"zero quantity", `{"item":"mouse","quantity":0,"price_cents":100,"currency":"USD"}`},
		{"negative price", `{"item":"mouse","quantity":1,"price_cents":-5,"currency":"USD"}`},
		{"unsupported currency", `{"item":"mouse","quantity":1,"price_cents":100,"currency":"JPY"}`},
		{"unknown field", `{"item":"mouse","quantity":1,"price_cents":100,"currency":"USD","extra":1}`},
		{"trailing garbage", `{"item":"mouse","quantity":1,"price_cents":100,"currency":"USD"}{}`},
		{"malformed json", `{"item":`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(srv.URL+"/api/v1/orders", "application/json", bytes.NewBufferString(tc.body))
			if err != nil {
				t.Fatalf("POST: %v", err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400 for %s, got %d", tc.name, resp.StatusCode)
			}
		})
	}
}

func TestConcurrentCreates(t *testing.T) {
	srv, _ := newTestServer()
	defer srv.Close()

	const workers = 20
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			resp, err := http.Post(
				srv.URL+"/api/v1/orders",
				"application/json",
				strings.NewReader(`{"item":"usb-c-cable","quantity":1,"price_cents":1500,"currency":"EUR"}`),
			)
			if err != nil {
				t.Errorf("concurrent POST: %v", err)
				return
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusCreated {
				t.Errorf("expected 201, got %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
}
