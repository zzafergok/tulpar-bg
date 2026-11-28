// Command modulegen scaffolds feature module files, migrations, and sqlc queries.
package main

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "modulegen: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: go run ./tools/modulegen <module_name>")
	}
	pkgName := strings.TrimSpace(args[0])
	if !namePattern.MatchString(pkgName) {
		return fmt.Errorf("module name %q must match ^[a-z][a-z0-9_]{1,30}$", pkgName)
	}

	pascalPlural := toPascal(pkgName)
	singular := strings.TrimSuffix(pkgName, "s")
	if singular == "" {
		singular = pkgName
	}
	pascalSingular := toPascal(singular)

	modDir := filepath.Clean(filepath.Join("internal", "modules", pkgName))
	if _, err := os.Stat(modDir); err == nil { //nolint:gosec // pkgName is validated strictly by namePattern
		return fmt.Errorf("module %q already exists at %s", pkgName, modDir)
	}
	if err := os.MkdirAll(modDir, 0o750); err != nil { //nolint:gosec // pkgName is validated strictly by namePattern
		return fmt.Errorf("create module dir: %w", err)
	}

	goFiles := map[string]string{
		"model.go":        renderModel(pkgName, pascalSingular),
		"errors.go":       renderErrors(pkgName, pascalSingular, singular),
		"repository.go":   renderRepo(pkgName, pascalSingular, pascalPlural),
		"service.go":      renderService(pkgName, pascalSingular),
		"service_test.go": renderServiceTest(pkgName, pascalSingular),
	}
	for filename, src := range goFiles {
		formatted, err := format.Source([]byte(src))
		if err != nil {
			return fmt.Errorf("format %s: %w", filename, err)
		}
		target := filepath.Join(modDir, filename)
		if err := os.WriteFile(target, formatted, 0o600); err != nil { //nolint:gosec // modDir is strictly constrained to internal/modules/<validated_name>
			return fmt.Errorf("write %s: %w", target, err)
		}
	}

	migNum, err := nextMigrationNumber(filepath.Join("db", "migrations"))
	if err != nil {
		return err
	}
	migFile := filepath.Join("db", "migrations", fmt.Sprintf("%05d_create_%s.sql", migNum, pkgName))
	if err := os.WriteFile(migFile, []byte(renderMigration(pkgName)), 0o600); err != nil { //nolint:gosec // pkgName is validated by namePattern
		return fmt.Errorf("write migration: %w", err)
	}

	queryFile := filepath.Join("db", "queries", pkgName+".sql")
	if err := os.WriteFile(queryFile, []byte(renderQueries(pkgName, pascalSingular, pascalPlural)), 0o600); err != nil { //nolint:gosec // pkgName is validated by namePattern
		return fmt.Errorf("write sqlc queries: %w", err)
	}

	fmt.Printf("created module %q:\n  - %s\n  - %s\n  - %s\nNext steps:\n  1. Run task generate (after adding endpoints to api/openapi.yaml)\n  2. Wire repository/service in internal/app/app.go\n",
		pkgName, modDir, migFile, queryFile)
	return nil
}

func toPascal(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

func nextMigrationNumber(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("read migrations dir: %w", err)
	}
	nums := []int{0}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			continue
		}
		if n, parseErr := strconv.Atoi(prefix); parseErr == nil {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	return nums[len(nums)-1] + 1, nil
}

func renderModel(pkg, entity string) string {
	return fmt.Sprintf(`// Package %s implements %s domain models, persistence, and service logic.
package %s

import (
	"time"

	"github.com/google/uuid"
)

// %s represents a domain %s record.
type %s struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
`, pkg, pkg, pkg, entity, pkg, entity)
}

func renderErrors(pkg, entity, singular string) string {
	upper := strings.ToUpper(singular)
	return fmt.Sprintf(`package %s

import "github.com/tulpar/tulpar-bg/internal/shared/errs"

// Err%sNotFound indicates the requested %s does not exist.
var Err%sNotFound = errs.NotFound("%s_NOT_FOUND", "%s not found")
`, pkg, entity, singular, entity, upper, singular)
}

func renderRepo(pkg, entity, plural string) string {
	return fmt.Sprintf(`package %s

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tulpar/tulpar-bg/internal/gen/db"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

// Repository manages PostgreSQL persistence for %s via sqlc.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository builds a PostgreSQL %s repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Create inserts a new %s record.
func (r *Repository) Create(ctx context.Context, id uuid.UUID, name string) (%s, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.Create%s(ctx, db.Create%sParams{
		ID:   id,
		Name: strings.TrimSpace(name),
	})
	if err != nil {
		return %s{}, fmt.Errorf("create %s: %%w", err)
	}
	return %s{
		ID:        row.ID,
		Name:      row.Name,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// GetByID fetches an active %s by primary key.
func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (%s, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.Get%sByID(ctx, id)
	if err != nil {
		if database.IsNotFound(err) {
			return %s{}, Err%sNotFound
		}
		return %s{}, fmt.Errorf("get %s by id: %%w", err)
	}
	return %s{
		ID:        row.ID,
		Name:      row.Name,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

// List returns active %s rows up to limit.
func (r *Repository) List(ctx context.Context, limit int32) ([]%s, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	rows, err := q.List%s(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list %s: %%w", err)
	}
	items := make([]%s, 0, len(rows))
	for _, row := range rows {
		items = append(items, %s{
			ID:        row.ID,
			Name:      row.Name,
			CreatedAt: row.CreatedAt.Time,
			UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return items, nil
}
`, pkg, pkg, pkg, entity, entity, entity, entity, entity, pkg, entity, entity, entity, entity, entity, entity, entity, pkg, entity, pkg, entity, plural, pkg, entity, entity)
}

func renderService(pkg, entity string) string {
	return fmt.Sprintf(`package %s

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// Store abstracts %s persistence for unit testing.
type Store interface {
	Create(ctx context.Context, id uuid.UUID, name string) (%s, error)
	GetByID(ctx context.Context, id uuid.UUID) (%s, error)
	List(ctx context.Context, limit int32) ([]%s, error)
}

// Service implements %s business logic.
type Service struct {
	store Store
}

// NewService creates a %s Service.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// Create validates input and persists a new %s record.
func (s *Service) Create(ctx context.Context, name string) (%s, error) {
	trimmed := strings.TrimSpace(name)
	if len(trimmed) < 2 {
		return %s{}, errs.Validation("name must be at least 2 characters", nil)
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	return s.store.Create(ctx, id, trimmed)
}

// Get returns a %s by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (%s, error) {
	return s.store.GetByID(ctx, id)
}

// List returns paginated %s records.
func (s *Service) List(ctx context.Context, limit int32) ([]%s, error) {
	return s.store.List(ctx, limit)
}
`, pkg, pkg, entity, entity, entity, pkg, pkg, entity, entity, entity, entity, entity, pkg, entity)
}

func renderServiceTest(pkg, entity string) string {
	return fmt.Sprintf(`package %s_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/modules/%s"
)

type fakeStore struct {
	items map[uuid.UUID]%s.%s
}

func (f *fakeStore) Create(_ context.Context, id uuid.UUID, name string) (%s.%s, error) {
	now := time.Now().UTC()
	rec := %s.%s{ID: id, Name: name, CreatedAt: now, UpdatedAt: now}
	f.items[id] = rec
	return rec, nil
}

func (f *fakeStore) GetByID(_ context.Context, id uuid.UUID) (%s.%s, error) {
	rec, ok := f.items[id]
	if !ok {
		return %s.%s{}, %s.Err%sNotFound
	}
	return rec, nil
}

func (f *fakeStore) List(_ context.Context, _ int32) ([]%s.%s, error) {
	out := make([]%s.%s, 0, len(f.items))
	for _, item := range f.items {
		out = append(out, item)
	}
	return out, nil
}

func TestService_CreateAndGet(t *testing.T) {
	svc := %s.NewService(&fakeStore{items: make(map[uuid.UUID]%s.%s)})

	_, err := svc.Create(context.Background(), " ")
	require.Error(t, err)

	created, err := svc.Create(context.Background(), "Sample Item")
	require.NoError(t, err)
	require.Equal(t, "Sample Item", created.Name)

	got, err := svc.Get(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
}
`, pkg, pkg, pkg, entity, pkg, entity, pkg, entity, pkg, entity, pkg, entity, pkg, entity, pkg, entity, pkg, entity, pkg, pkg, entity)
}

func renderMigration(table string) string {
	return fmt.Sprintf(`-- +goose Up
CREATE TABLE IF NOT EXISTS %s (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

-- +goose Down
DROP TABLE IF EXISTS %s;
`, table, table)
}

func renderQueries(table, entity, plural string) string {
	return fmt.Sprintf(`-- name: Create%s :one
INSERT INTO %s (id, name)
VALUES ($1, $2)
RETURNING id, name, created_at, updated_at;

-- name: Get%sByID :one
SELECT id, name, created_at, updated_at
FROM %s
WHERE id = $1 AND deleted_at IS NULL;

-- name: List%s :many
SELECT id, name, created_at, updated_at
FROM %s
WHERE deleted_at IS NULL
ORDER BY id DESC
LIMIT $1;
`, entity, table, entity, table, plural, table)
}
