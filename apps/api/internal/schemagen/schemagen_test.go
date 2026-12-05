package schemagen

import (
	"bytes"
	"testing"

	"pclaptop/api/internal/catalogschema"
)

// TestGeneratedSchemasAreUpToDate is the freshness guard that replaces CI: it
// regenerates in memory and compares with the committed documents, so editing a
// struct tag without running `pnpm gen` fails the normal test run.
func TestGeneratedSchemasAreUpToDate(t *testing.T) {
	files, err := Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	for name, committed := range map[string][]byte{
		ProductFile:        catalogschema.ProductSchema(),
		ProductInputFile:   catalogschema.ProductInputSchema(),
		ProductUpdateFile:  catalogschema.ProductUpdateSchema(),
		CategoryFile:       catalogschema.CategorySchema(),
		CategoryUpdateFile: catalogschema.CategoryUpdateSchema(),
	} {
		if !bytes.Equal(files[name], committed) {
			t.Fatalf("%s is stale: run pnpm gen from the repository root", name)
		}
	}

	// A new document that nobody compares would drift without a failure, so the
	// counts must agree too.
	if len(files) != 5 {
		t.Fatalf("Generate writes %d documents; add the new one to this guard", len(files))
	}
}
