package jsonstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

// Deleting one product must not alter any other record: the rewrite is a whole
// array, so a mistake in the copy would silently damage the rest of the file.
func TestDeleteProductLeavesTheOtherRecordsUntouched(t *testing.T) {
	dir, s := loadValidIn(t)
	before, err := readFile[catalog.Product](filepath.Join(dir, productsFile), quietLogger())
	if err != nil {
		t.Fatalf("reading %s: %v", productsFile, err)
	}

	if err := s.DeleteProduct(context.Background(), "asus-tuf-a15"); err != nil {
		t.Fatalf("DeleteProduct: %v", err)
	}

	after, err := readFile[catalog.Product](filepath.Join(dir, productsFile), quietLogger())
	if err != nil {
		t.Fatalf("re-reading %s: %v", productsFile, err)
	}
	if len(after) != len(before)-1 {
		t.Fatalf("expected %d products on disk, got %d", len(before)-1, len(after))
	}
	got := make(map[string]catalog.Product, len(after))
	for _, p := range after {
		got[p.Slug] = p
	}
	for _, want := range before {
		if want.Slug == "asus-tuf-a15" {
			continue
		}
		g, ok := got[want.Slug]
		if !ok || !reflect.DeepEqual(g, want) {
			t.Fatalf("deleting asus-tuf-a15 altered %s: got %+v want %+v", want.Slug, g, want)
		}
	}
}

// Emptying the catalogue must write [] and not null: the loader and the contract
// both promise an array, and a nil slice would marshal to null.
func TestDeleteEveryProductWritesAnEmptyArrayThatReloads(t *testing.T) {
	dir, s := loadValidIn(t)

	for _, p := range readProductsFromDisk(t, dir) {
		if err := s.DeleteProduct(context.Background(), p.Slug); err != nil {
			t.Fatalf("DeleteProduct(%s): %v", p.Slug, err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, productsFile))
	if err != nil {
		t.Fatalf("reading %s: %v", productsFile, err)
	}
	if string(raw) != "[]\n" {
		t.Fatalf("expected an empty JSON array with a trailing newline, got %q", raw)
	}

	reloaded, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("reloading the emptied catalogue: %v", err)
	}
	list, err := reloaded.ListProducts(context.Background(), store.ProductFilter{})
	if err != nil || len(list) != 0 {
		t.Fatalf("expected 0 products after reload, got %d (%v)", len(list), err)
	}
}

// Two deletes of the same slug cannot both succeed: the lock plus the index
// check make the second one a not-found.
func TestConcurrentDeletesOfTheSameSlugOnlyOneWins(t *testing.T) {
	dir, s := loadValidIn(t)

	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = s.DeleteProduct(context.Background(), "asus-tuf-a15")
		}(i)
	}
	wg.Wait()

	ok, missing := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, store.ErrNotFound):
			missing++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || missing != workers-1 {
		t.Fatalf("expected 1 success and %d not-found, got %d and %d", workers-1, ok, missing)
	}
	if products := readProductsFromDisk(t, dir); len(products) != 3 {
		t.Fatalf("expected 3 products on disk, got %d", len(products))
	}
}

// A failed write must leave memory unchanged, exactly like the create path.
func TestDeleteCategoryLeavesMemoryUnchangedWhenTheWriteFails(t *testing.T) {
	dir, s := loadValidIn(t)
	if _, err := s.CreateCategory(context.Background(), catalog.Category{Slug: "sillas", Label: "Sillas"}); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}

	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("removing the data directory: %v", err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("blocking the data directory: %v", err)
	}

	if err := s.DeleteCategory(context.Background(), "sillas"); err == nil {
		t.Fatal("expected the write to fail")
	}
	if _, err := s.GetCategory(context.Background(), "sillas"); err != nil {
		t.Fatalf("the category must remain after a failed write: %v", err)
	}
}
