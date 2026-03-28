package invoice

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler exposes REST endpoints for invoices.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

// RegisterRoutes sets up invoice endpoints on the router.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/invoices", h.list)
	r.Get("/api/invoices/{id}", h.get)
	r.Post("/api/invoices/{id}/mark-paid", h.markPaid)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := ownerIDFromContext(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	filter := ListFilter{
		OwnerID: ownerID,
		Limit:   20,
	}

	if s := r.URL.Query().Get("status"); s != "" {
		status := Status(s)
		filter.Status = &status
	}

	if s := r.URL.Query().Get("customer_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filter.CustomerID = &id
		}
	}

	if s := r.URL.Query().Get("from"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filter.From = &t
		}
	}

	if s := r.URL.Query().Get("to"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filter.To = &t
		}
	}

	if s := r.URL.Query().Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && n <= 100 {
			filter.Limit = n
		}
	}

	if s := r.URL.Query().Get("offset"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			filter.Offset = n
		}
	}

	invoices, total, err := h.service.List(r.Context(), filter)
	if err != nil {
		h.logger.Error("failed to list invoices", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"invoices": invoices,
		"total":    total,
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}

	inv, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.logger.Error("failed to get invoice", "error", err)
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// Verify ownership
	ownerID, ok := ownerIDFromContext(r)
	if !ok || inv.OwnerID != ownerID {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	respondJSON(w, http.StatusOK, inv)
}

func (h *Handler) markPaid(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "invalid invoice id", http.StatusBadRequest)
		return
	}

	inv, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	ownerID, ok := ownerIDFromContext(r)
	if !ok || inv.OwnerID != ownerID {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	if err := h.service.MarkPaid(r.Context(), id, time.Now()); err != nil {
		h.logger.Error("failed to mark paid", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{"status": "paid"})
}

// ownerIDFromContext extracts the owner ID set by auth middleware.
// TODO: implement properly once auth middleware is in place.
func ownerIDFromContext(r *http.Request) (uuid.UUID, bool) {
	idStr := r.Header.Get("X-Owner-ID") // Temporary: replaced by JWT middleware
	id, err := uuid.Parse(idStr)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
