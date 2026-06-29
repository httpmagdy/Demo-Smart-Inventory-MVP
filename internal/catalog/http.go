package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

type server struct {
	store Store
}

func NewServer(store Store) http.Handler {
	srv := &server{store: store}
	mux := http.NewServeMux()

	for _, prefix := range []string{"/products", "/v1/products", "/public/products", "/v1/public/products"} {
		mux.HandleFunc("GET "+prefix, srv.handleListProducts)
		mux.HandleFunc("GET "+prefix+"/{id}", srv.handleGetProduct)
	}

	return mux
}

func (s *server) handleListProducts(w http.ResponseWriter, r *http.Request) {
	params, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.store.ListActiveProducts(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list products")
		return
	}

	response := map[string]any{
		"items":       result.Items,
		"page":        result.Page,
		"page_size":   result.PageSize,
		"total_items": result.TotalItems,
		"total_pages": result.TotalPages,
		"pagination": map[string]any{
			"page":        result.Page,
			"page_size":   result.PageSize,
			"total_items": result.TotalItems,
			"total_pages": result.TotalPages,
		},
	}

	writeJSON(w, http.StatusOK, response)
}

func (s *server) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "product id is required")
		return
	}

	product, err := s.store.GetActiveProduct(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "failed to load product")
		return
	}

	writeJSON(w, http.StatusOK, product)
}

func parsePagination(r *http.Request) (PaginationParams, error) {
	query := r.URL.Query()

	pageSize, err := parseOptionalInt(firstNonEmpty(
		query.Get("page_size"),
		query.Get("per_page"),
		query.Get("limit"),
	), defaultPageSize)
	if err != nil {
		return PaginationParams{}, fmt.Errorf("page_size must be a positive integer")
	}

	if pageSize < 1 {
		return PaginationParams{}, fmt.Errorf("page_size must be at least 1")
	}

	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	pageValue := query.Get("page")
	if pageValue == "" && query.Get("offset") != "" {
		offset, err := parseOptionalInt(query.Get("offset"), 0)
		if err != nil || offset < 0 {
			return PaginationParams{}, fmt.Errorf("offset must be a non-negative integer")
		}

		return PaginationParams{
			Page:     (offset / pageSize) + 1,
			PageSize: pageSize,
		}, nil
	}

	page, err := parseOptionalInt(pageValue, defaultPage)
	if err != nil || page < 1 {
		return PaginationParams{}, fmt.Errorf("page must be a positive integer")
	}

	return PaginationParams{
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func parseOptionalInt(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}

	return value, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{
		"error": message,
	})
}
