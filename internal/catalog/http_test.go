package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubStore struct {
	listResult   PaginatedProducts
	listErr      error
	detailResult Product
	detailErr    error

	lastPagination PaginationParams
	lastProductID  string
}

func (s *stubStore) ListActiveProducts(_ context.Context, params PaginationParams) (PaginatedProducts, error) {
	s.lastPagination = params
	return s.listResult, s.listErr
}

func (s *stubStore) GetActiveProduct(_ context.Context, id string) (Product, error) {
	s.lastProductID = id
	return s.detailResult, s.detailErr
}

func TestListProductsSupportsPagination(t *testing.T) {
	store := &stubStore{
		listResult: PaginatedProducts{
			Items: []Product{
				{"id": "product-2", "name": "Desk Lamp"},
			},
			Page:       2,
			PageSize:   1,
			TotalItems: 3,
			TotalPages: 3,
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/products?page=2&page_size=1", nil)
	response := httptest.NewRecorder()

	NewServer(store).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	if store.lastPagination.Page != 2 {
		t.Fatalf("expected page 2, got %d", store.lastPagination.Page)
	}

	if store.lastPagination.PageSize != 1 {
		t.Fatalf("expected page size 1, got %d", store.lastPagination.PageSize)
	}

	var payload struct {
		Items      []map[string]any `json:"items"`
		Page       int              `json:"page"`
		PageSize   int              `json:"page_size"`
		TotalItems int              `json:"total_items"`
		TotalPages int              `json:"total_pages"`
		Pagination struct {
			Page       int `json:"page"`
			PageSize   int `json:"page_size"`
			TotalItems int `json:"total_items"`
			TotalPages int `json:"total_pages"`
		} `json:"pagination"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if payload.Page != 2 || payload.PageSize != 1 {
		t.Fatalf("unexpected top-level pagination: %+v", payload)
	}

	if payload.TotalItems != 3 || payload.TotalPages != 3 {
		t.Fatalf("unexpected totals: %+v", payload)
	}

	if payload.Pagination.Page != 2 || payload.Pagination.PageSize != 1 {
		t.Fatalf("unexpected nested pagination: %+v", payload.Pagination)
	}

	if len(payload.Items) != 1 || payload.Items[0]["id"] != "product-2" {
		t.Fatalf("unexpected items payload: %+v", payload.Items)
	}
}

func TestGetProductIncludesOrderedImages(t *testing.T) {
	store := &stubStore{
		detailResult: Product{
			"id":   "product-1",
			"name": "Wireless Headphones",
			"images": []Product{
				{"id": "image-1", "sort_order": 1, "url": "https://example.com/1.png"},
				{"id": "image-2", "sort_order": 2, "url": "https://example.com/2.png"},
			},
		},
	}

	request := httptest.NewRequest(http.MethodGet, "/products/product-1", nil)
	response := httptest.NewRecorder()

	NewServer(store).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	if store.lastProductID != "product-1" {
		t.Fatalf("expected product id product-1, got %s", store.lastProductID)
	}

	var payload struct {
		ID     string                   `json:"id"`
		Images []map[string]interface{} `json:"images"`
	}

	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if payload.ID != "product-1" {
		t.Fatalf("unexpected product id: %s", payload.ID)
	}

	if len(payload.Images) != 2 {
		t.Fatalf("expected 2 images, got %d", len(payload.Images))
	}

	if payload.Images[0]["id"] != "image-1" || payload.Images[1]["id"] != "image-2" {
		t.Fatalf("images were not returned in order: %+v", payload.Images)
	}
}
