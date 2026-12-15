package orders

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/devops-academy/go-service/internal/middleware"
	"github.com/devops-academy/go-service/internal/version"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const maxBodyBytes = 64 * 1024 // 64 KiB

var allowedCurrencies = map[string]bool{
	"USD": true,
	"EUR": true,
	"GBP": true,
}

// Handler wires HTTP endpoints for orders, health, readiness, and metrics.
type Handler struct {
	store       *Store
	ready       *atomic.Bool
	serviceName string
	buildInfo   version.Info
}

// NewHandler creates a Handler with the given dependencies.
func NewHandler(store *Store, ready *atomic.Bool, serviceName string, buildInfo version.Info) *Handler {
	return &Handler{
		store:       store,
		ready:       ready,
		serviceName: serviceName,
		buildInfo:   buildInfo,
	}
}

// Routes registers all HTTP routes on a Go 1.22+ ServeMux.
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealthz)
	mux.HandleFunc("GET /readyz", h.handleReadyz)
	mux.Handle("GET /metrics", promhttp.Handler())

	mux.HandleFunc("POST /api/v1/orders", h.handleCreate)
	mux.HandleFunc("GET /api/v1/orders", h.handleList)
	mux.HandleFunc("GET /api/v1/orders/{id}", h.handleGet)
	mux.HandleFunc("DELETE /api/v1/orders/{id}", h.handleDelete)
	return mux
}

func (h *Handler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":     "ok",
		"service":    h.serviceName,
		"version":    h.buildInfo.Version,
		"commit":     h.buildInfo.Commit,
		"build_date": h.buildInfo.BuildDate,
	})
}

func (h *Handler) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if !h.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "draining",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
	})
}

type createOrderRequest struct {
	Item       string `json:"item"`
	Quantity   int    `json:"quantity"`
	PriceCents int64  `json:"price_cents"`
	Currency   string `json:"currency"`
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, r, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req createOrderRequest
	if err := dec.Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, r, http.StatusRequestEntityTooLarge, "request body exceeds 64 KiB limit")
			return
		}
		writeError(w, r, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, r, http.StatusBadRequest, "request body must contain a single JSON object")
		return
	}

	req.Item = strings.TrimSpace(req.Item)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))

	if req.Item == "" || len(req.Item) > 120 {
		writeError(w, r, http.StatusBadRequest, "item is required and must be 1-120 characters")
		return
	}
	if req.Quantity < 1 || req.Quantity > 10000 {
		writeError(w, r, http.StatusBadRequest, "quantity must be between 1 and 10000")
		return
	}
	if req.PriceCents <= 0 {
		writeError(w, r, http.StatusBadRequest, "price_cents must be greater than 0")
		return
	}
	if !allowedCurrencies[req.Currency] {
		writeError(w, r, http.StatusBadRequest, "currency must be one of USD, EUR, GBP")
		return
	}

	order := h.store.Create(req.Item, req.Quantity, req.PriceCents, req.Currency)
	writeJSON(w, http.StatusCreated, order)
}

func (h *Handler) handleList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"orders": h.store.List(),
	})
}

func (h *Handler) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	order, err := h.store.Get(id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "order not found")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *Handler) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.store.Delete(id); errors.Is(err, ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "order not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	writeJSON(w, status, map[string]string{
		"error":      msg,
		"request_id": middleware.RequestIDFromContext(r.Context()),
	})
}
