package jsonstore

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

func TestDeleteProductPersistsAndFreesTheSlug(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	if err := s.DeleteProduct(ctx, "asus-tuf-a15"); err != nil {
		t.Fatalf("DeleteProduct: %v", err)
	}

	products := readProductsFromDisk(t, dir)
	if len(products) != 3 {
		t.Fatalf("expected 3 products on disk, got %d", len(products))
	}
	for _, p := range products {
		if p.Slug == "asus-tuf-a15" {
			t.Fatal("the deleted product is still in products.json")
		}
	}

	// The removed position shifts every later one, so the index has to be
	// rebuilt: this lookup would hit the wrong record with a stale map.
	if _, err := s.GetProduct(ctx, "lg-ultragear-24"); err != nil {
		t.Fatalf("a product after the removed one must still resolve: %v", err)
	}

	// The slug is free again: a stale index would answer a conflict.
	reused := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	reused.Slug = "asus-tuf-a15"
	if _, err := s.CreateProduct(ctx, reused); err != nil {
		t.Fatalf("the deleted slug must be reusable: %v", err)
	}
}

func TestDeleteProductMissingIsNotFound(t *testing.T) {
	_, s := loadValidIn(t)

	if err := s.DeleteProduct(context.Background(), "does-not-exist"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteCategoryRefusesWhileProductsPointAtIt(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	before, err := os.ReadFile(filepath.Join(dir, categoriesFile))
	if err != nil {
		t.Fatalf("reading %s: %v", categoriesFile, err)
	}

	if err := s.DeleteCategory(ctx, "equipos"); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	after, err := os.ReadFile(filepath.Join(dir, categoriesFile))
	if err != nil {
		t.Fatalf("re-reading %s: %v", categoriesFile, err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a refused delete must leave categories.json untouched")
	}
	if _, err := s.GetCategory(ctx, "equipos"); err != nil {
		t.Fatalf("a refused delete must leave the category in place: %v", err)
	}
}

func TestDeleteCategoryPersistsOnceNoProductPointsAtIt(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	if _, err := s.CreateCategory(ctx, catalog.Category{Slug: "sillas", Label: "Sillas"}); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if err := s.DeleteCategory(ctx, "sillas"); err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	if _, err := s.GetCategory(ctx, "sillas"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after the delete, got %v", err)
	}

	categories, err := readFile[catalog.Category](filepath.Join(dir, categoriesFile), quietLogger())
	if err != nil {
		t.Fatalf("re-reading %s: %v", categoriesFile, err)
	}
	for _, c := range categories {
		if c.Slug == "sillas" {
			t.Fatal("the deleted category is still in categories.json")
		}
	}
}

func TestDeleteProductLeavesMemoryUnchangedWhenTheWriteFails(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	// Same trick as the create test: replacing the directory with a file makes
	// the write fail in a way no permission flag can fake on every platform.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("removing the data directory: %v", err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("blocking the data directory: %v", err)
	}

	if err := s.DeleteProduct(ctx, "asus-tuf-a15"); err == nil {
		t.Fatal("expected the write to fail")
	}
	if _, err := s.GetProduct(ctx, "asus-tuf-a15"); err != nil {
		t.Fatalf("the product must remain after a failed write: %v", err)
	}
}
