package metadata

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("file metadata not found")

type File struct {
	ID               string    `json:"id"`
	Folder           string    `json:"folder"`
	OriginalName     string    `json:"originalName,omitempty"`
	StoredName       string    `json:"storedName"`
	RelativePath     string    `json:"relativePath"`
	ContentType      string    `json:"contentType,omitempty"`
	Size             int64     `json:"size"`
	ProductID        string    `json:"productId,omitempty"`
	ExternalMetaJSON string    `json:"metadata,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type Repository struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Repository, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	repo := &Repository{pool: pool}
	if err := repo.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return repo, nil
}

func (r *Repository) Close() error {
	r.pool.Close()
	return nil
}

func (r *Repository) migrate(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
CREATE TABLE IF NOT EXISTS files (
  id TEXT PRIMARY KEY,
  folder TEXT NOT NULL,
  original_name TEXT,
  stored_name TEXT NOT NULL,
  relative_path TEXT NOT NULL UNIQUE,
  content_type TEXT,
  size BIGINT NOT NULL,
  product_id TEXT,
  external_meta_json JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_files_product_id ON files(product_id);
CREATE INDEX IF NOT EXISTS idx_files_folder ON files(folder);
`)
	if err != nil {
		return fmt.Errorf("migrate metadata database: %w", err)
	}
	return nil
}

func (r *Repository) Upsert(ctx context.Context, f File) (File, error) {
	now := time.Now().UTC()
	if f.CreatedAt.IsZero() {
		f.CreatedAt = now
	}
	f.UpdatedAt = now

	_, err := r.pool.Exec(ctx, `
INSERT INTO files (id, folder, original_name, stored_name, relative_path, content_type, size, product_id, external_meta_json, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::jsonb, $10, $11)
ON CONFLICT(id) DO UPDATE SET
  folder = excluded.folder,
  original_name = excluded.original_name,
  stored_name = excluded.stored_name,
  relative_path = excluded.relative_path,
  content_type = excluded.content_type,
  size = excluded.size,
  product_id = excluded.product_id,
  external_meta_json = excluded.external_meta_json,
  updated_at = excluded.updated_at
`, f.ID, f.Folder, f.OriginalName, f.StoredName, f.RelativePath, f.ContentType, f.Size, f.ProductID, f.ExternalMetaJSON, f.CreatedAt, f.UpdatedAt)
	if err != nil {
		return File{}, fmt.Errorf("upsert file metadata: %w", err)
	}
	return r.Get(ctx, f.ID)
}

func (r *Repository) Get(ctx context.Context, id string) (File, error) {
	row := r.pool.QueryRow(ctx, `
SELECT id, folder, original_name, stored_name, relative_path, content_type, size, product_id, COALESCE(external_meta_json::text, ''), created_at, updated_at
FROM files
WHERE id = $1
`, id)
	return scanFile(row)
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM files WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete file metadata: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanFile(s scanner) (File, error) {
	var f File
	err := s.Scan(&f.ID, &f.Folder, &f.OriginalName, &f.StoredName, &f.RelativePath, &f.ContentType, &f.Size, &f.ProductID, &f.ExternalMetaJSON, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, fmt.Errorf("scan file metadata: %w", err)
	}
	return f, nil
}
