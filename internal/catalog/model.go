package catalog

import (
	"context"
	"errors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

var ErrNotFound = errors.New("catalog resource not found")

type Product map[string]any

type PaginationParams struct {
	Page     int
	PageSize int
}

func (p PaginationParams) Offset() int {
	return (p.Page - 1) * p.PageSize
}

type PaginatedProducts struct {
	Items      []Product
	Page       int
	PageSize   int
	TotalItems int64
	TotalPages int
}

type Store interface {
	ListActiveProducts(ctx context.Context, params PaginationParams) (PaginatedProducts, error)
	GetActiveProduct(ctx context.Context, id string) (Product, error)
}
