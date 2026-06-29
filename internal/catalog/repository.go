package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

type PostgresRepository struct {
	db *sql.DB

	mu     sync.RWMutex
	schema *schemaMetadata
}

type schemaMetadata struct {
	productsTable    qualifiedTable
	imagesTable      *qualifiedTable
	productPKColumn  string
	imagePKColumn    string
	imageFKColumn    string
	activePredicate  string
	imageOrderColumn string
}

type qualifiedTable struct {
	Schema string
	Name   string
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) ListActiveProducts(ctx context.Context, params PaginationParams) (PaginatedProducts, error) {
	schema, err := r.ensureSchema(ctx)
	if err != nil {
		return PaginatedProducts{}, err
	}

	countQuery := fmt.Sprintf(
		`SELECT COUNT(*) FROM %s p WHERE %s`,
		schema.productsTable.SQL(),
		schema.activePredicate,
	)

	var totalItems int64
	if err := r.db.QueryRowContext(ctx, countQuery).Scan(&totalItems); err != nil {
		return PaginatedProducts{}, fmt.Errorf("count products: %w", err)
	}

	itemsQuery := fmt.Sprintf(`
SELECT COALESCE(json_agg(row_to_json(product_row)), '[]'::json)
FROM (
    SELECT p.*
    FROM %s p
    WHERE %s
    ORDER BY p.%s ASC
    LIMIT $1 OFFSET $2
) AS product_row
`,
		schema.productsTable.SQL(),
		schema.activePredicate,
		quoteIdentifier(schema.productPKColumn),
	)

	var rawItems []byte
	if err := r.db.QueryRowContext(ctx, itemsQuery, params.PageSize, params.Offset()).Scan(&rawItems); err != nil {
		return PaginatedProducts{}, fmt.Errorf("list products: %w", err)
	}

	items, err := decodeProducts(rawItems)
	if err != nil {
		return PaginatedProducts{}, err
	}

	return PaginatedProducts{
		Items:      items,
		Page:       params.Page,
		PageSize:   params.PageSize,
		TotalItems: totalItems,
		TotalPages: calculateTotalPages(totalItems, params.PageSize),
	}, nil
}

func (r *PostgresRepository) GetActiveProduct(ctx context.Context, id string) (Product, error) {
	schema, err := r.ensureSchema(ctx)
	if err != nil {
		return nil, err
	}

	productQuery := fmt.Sprintf(`
SELECT row_to_json(product_row)
FROM (
    SELECT p.*
    FROM %s p
    WHERE %s
      AND p.%s::text = $1
    LIMIT 1
) AS product_row
`,
		schema.productsTable.SQL(),
		schema.activePredicate,
		quoteIdentifier(schema.productPKColumn),
	)

	var rawProduct []byte
	if err := r.db.QueryRowContext(ctx, productQuery, id).Scan(&rawProduct); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}

		return nil, fmt.Errorf("load product: %w", err)
	}

	product, err := decodeProduct(rawProduct)
	if err != nil {
		return nil, err
	}

	images := []Product{}
	if schema.imagesTable != nil && schema.imageFKColumn != "" {
		imagesQuery := fmt.Sprintf(`
SELECT COALESCE(
    json_agg(
        row_to_json(image_row)
        ORDER BY image_row.%s ASC NULLS LAST, image_row.%s ASC
    ),
    '[]'::json
)
FROM (
    SELECT pi.*
    FROM %s pi
    WHERE pi.%s::text = $1
) AS image_row
`,
			quoteIdentifier(schema.imageOrderColumn),
			quoteIdentifier(schema.imagePKColumn),
			schema.imagesTable.SQL(),
			quoteIdentifier(schema.imageFKColumn),
		)

		var rawImages []byte
		if err := r.db.QueryRowContext(ctx, imagesQuery, id).Scan(&rawImages); err != nil {
			return nil, fmt.Errorf("load product images: %w", err)
		}

		images, err = decodeProducts(rawImages)
		if err != nil {
			return nil, err
		}
	}

	product["images"] = images
	return product, nil
}

func (r *PostgresRepository) ensureSchema(ctx context.Context) (schemaMetadata, error) {
	r.mu.RLock()
	if r.schema != nil {
		schema := *r.schema
		r.mu.RUnlock()
		return schema, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.schema != nil {
		return *r.schema, nil
	}

	schema, err := r.discoverSchema(ctx)
	if err != nil {
		return schemaMetadata{}, err
	}

	r.schema = &schema
	return schema, nil
}

func (r *PostgresRepository) discoverSchema(ctx context.Context) (schemaMetadata, error) {
	productsTable, err := r.discoverTable(ctx, []string{"products", "catalog_products", "public_products"})
	if err != nil {
		return schemaMetadata{}, err
	}

	productColumns, err := r.discoverColumns(ctx, productsTable)
	if err != nil {
		return schemaMetadata{}, err
	}

	productPKColumn, err := r.discoverPrimaryKey(ctx, productsTable)
	if err != nil {
		if _, ok := productColumns["id"]; !ok {
			return schemaMetadata{}, fmt.Errorf("discover products primary key: %w", err)
		}

		productPKColumn = "id"
	}

	schema := schemaMetadata{
		productsTable:   productsTable,
		productPKColumn: productPKColumn,
		activePredicate: buildActivePredicate(productColumns),
	}

	imagesTable, found, err := r.discoverOptionalTable(ctx, []string{"product_images", "catalog_product_images", "images"})
	if err != nil {
		return schemaMetadata{}, err
	}

	if !found {
		return schema, nil
	}

	imageColumns, err := r.discoverColumns(ctx, imagesTable)
	if err != nil {
		return schemaMetadata{}, err
	}

	imagePKColumn, err := r.discoverPrimaryKey(ctx, imagesTable)
	if err != nil {
		if _, ok := imageColumns["id"]; !ok {
			return schemaMetadata{}, fmt.Errorf("discover product_images primary key: %w", err)
		}

		imagePKColumn = "id"
	}

	imageFKColumn, err := r.discoverForeignKeyToTable(ctx, imagesTable, productsTable)
	if err != nil {
		if _, ok := imageColumns["product_id"]; !ok {
			return schemaMetadata{}, fmt.Errorf("discover product_images foreign key: %w", err)
		}

		imageFKColumn = "product_id"
	}

	orderColumn := chooseImageOrderColumn(imageColumns, imagePKColumn)

	schema.imagesTable = &imagesTable
	schema.imagePKColumn = imagePKColumn
	schema.imageFKColumn = imageFKColumn
	schema.imageOrderColumn = orderColumn

	return schema, nil
}

func (r *PostgresRepository) discoverTable(ctx context.Context, candidates []string) (qualifiedTable, error) {
	table, found, err := r.discoverOptionalTable(ctx, candidates)
	if err != nil {
		return qualifiedTable{}, err
	}

	if !found {
		return qualifiedTable{}, fmt.Errorf("none of the candidate tables exist: %s", strings.Join(candidates, ", "))
	}

	return table, nil
}

func (r *PostgresRepository) discoverOptionalTable(ctx context.Context, candidates []string) (qualifiedTable, bool, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT table_schema, table_name
FROM information_schema.tables
WHERE table_type = 'BASE TABLE'
  AND table_schema NOT IN ('pg_catalog', 'information_schema')
`)
	if err != nil {
		return qualifiedTable{}, false, fmt.Errorf("list tables: %w", err)
	}
	defer rows.Close()

	bestScore := len(candidates) + 10
	var best qualifiedTable
	found := false

	for rows.Next() {
		var table qualifiedTable
		if err := rows.Scan(&table.Schema, &table.Name); err != nil {
			return qualifiedTable{}, false, fmt.Errorf("scan table: %w", err)
		}

		index := indexOf(candidates, table.Name)
		if index < 0 {
			continue
		}

		score := index * 10
		if table.Schema != "public" {
			score++
		}

		if !found || score < bestScore {
			best = table
			bestScore = score
			found = true
		}
	}

	if err := rows.Err(); err != nil {
		return qualifiedTable{}, false, fmt.Errorf("iterate tables: %w", err)
	}

	return best, found, nil
}

func (r *PostgresRepository) discoverColumns(ctx context.Context, table qualifiedTable) (map[string]struct{}, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT column_name
FROM information_schema.columns
WHERE table_schema = $1
  AND table_name = $2
`, table.Schema, table.Name)
	if err != nil {
		return nil, fmt.Errorf("list columns for %s: %w", table.SQL(), err)
	}
	defer rows.Close()

	columns := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan column for %s: %w", table.SQL(), err)
		}

		columns[name] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate columns for %s: %w", table.SQL(), err)
	}

	return columns, nil
}

func (r *PostgresRepository) discoverPrimaryKey(ctx context.Context, table qualifiedTable) (string, error) {
	query := `
SELECT kcu.column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_name = kcu.constraint_name
 AND tc.table_schema = kcu.table_schema
WHERE tc.constraint_type = 'PRIMARY KEY'
  AND tc.table_schema = $1
  AND tc.table_name = $2
ORDER BY kcu.ordinal_position
LIMIT 1
`

	var column string
	if err := r.db.QueryRowContext(ctx, query, table.Schema, table.Name).Scan(&column); err != nil {
		return "", err
	}

	return column, nil
}

func (r *PostgresRepository) discoverForeignKeyToTable(ctx context.Context, table, target qualifiedTable) (string, error) {
	query := `
SELECT kcu.column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON tc.constraint_name = kcu.constraint_name
 AND tc.table_schema = kcu.table_schema
JOIN information_schema.constraint_column_usage ccu
  ON ccu.constraint_name = tc.constraint_name
 AND ccu.table_schema = tc.table_schema
WHERE tc.constraint_type = 'FOREIGN KEY'
  AND tc.table_schema = $1
  AND tc.table_name = $2
  AND ccu.table_schema = $3
  AND ccu.table_name = $4
LIMIT 1
`

	var column string
	if err := r.db.QueryRowContext(ctx, query, table.Schema, table.Name, target.Schema, target.Name).Scan(&column); err != nil {
		return "", err
	}

	return column, nil
}

func chooseImageOrderColumn(columns map[string]struct{}, imagePKColumn string) string {
	for _, candidate := range []string{"sort_order", "position", "display_order", "order_index", "sequence", "rank"} {
		if _, ok := columns[candidate]; ok {
			return candidate
		}
	}

	return imagePKColumn
}

func buildActivePredicate(columns map[string]struct{}) string {
	if _, ok := columns["is_active"]; ok {
		return `p."is_active" = TRUE`
	}

	if _, ok := columns["active"]; ok {
		return `p."active" = TRUE`
	}

	if _, ok := columns["status"]; ok {
		return `LOWER(COALESCE(p."status"::text, '')) = 'active'`
	}

	return `TRUE`
}

func decodeProducts(raw []byte) ([]Product, error) {
	items := []Product{}
	if len(raw) == 0 {
		return items, nil
	}

	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("decode products JSON: %w", err)
	}

	return items, nil
}

func decodeProduct(raw []byte) (Product, error) {
	item := Product{}
	if len(raw) == 0 {
		return nil, ErrNotFound
	}

	if err := json.Unmarshal(raw, &item); err != nil {
		return nil, fmt.Errorf("decode product JSON: %w", err)
	}

	return item, nil
}

func calculateTotalPages(totalItems int64, pageSize int) int {
	if totalItems == 0 {
		return 0
	}

	return int((totalItems + int64(pageSize) - 1) / int64(pageSize))
}

func indexOf(values []string, target string) int {
	for index, value := range values {
		if value == target {
			return index
		}
	}

	return -1
}

func quoteIdentifier(identifier string) string {
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

func (t qualifiedTable) SQL() string {
	return quoteIdentifier(t.Schema) + "." + quoteIdentifier(t.Name)
}
