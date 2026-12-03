// Package schemagen reflects the catalog structs into the JSON Schema documents
// the API validates against and the front-end contract is generated from.
//
// Only cmd/gen-schema and its own test import this package, so the reflection
// dependency never reaches the API binary.
package schemagen

import (
	"encoding/json"
	"fmt"

	"github.com/invopop/jsonschema"

	"pclaptop/api/internal/catalog"
)

// File names of the generated documents, relative to internal/catalogschema.
const (
	ProductFile  = "product.schema.json"
	CategoryFile = "category.schema.json"
)

// Generate returns the JSON Schema documents for the catalogue, keyed by file
// name. The output is deterministic: the same structs always produce the same
// bytes, which is what makes the freshness check meaningful.
func Generate() (map[string][]byte, error) {
	product, err := document(&catalog.Product{})
	if err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}
	if err := requireNonEmptySpecs(product); err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}
	if err := requireStorageRules(product); err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}

	category, err := document(&catalog.Category{})
	if err != nil {
		return nil, fmt.Errorf("category schema: %w", err)
	}

	productJSON, err := marshal(product)
	if err != nil {
		return nil, err
	}
	categoryJSON, err := marshal(category)
	if err != nil {
		return nil, err
	}

	return map[string][]byte{
		ProductFile:  productJSON,
		CategoryFile: categoryJSON,
	}, nil
}

func document(v any) (*jsonschema.Schema, error) {
	reflector := new(jsonschema.Reflector)
	// Required comes from the tag, not from the absence of omitempty, so every
	// rule is explicit in the struct and optional fields stay optional.
	reflector.RequiredFromJSONSchemaTags = true

	schema := reflector.Reflect(v)
	if schema == nil {
		return nil, fmt.Errorf("reflection produced no schema")
	}
	return schema, nil
}

func marshal(schema *jsonschema.Schema) ([]byte, error) {
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding schema: %w", err)
	}
	return append(data, '\n'), nil
}

// requireNonEmptySpecs applies the one rule the tag vocabulary cannot express:
// every entry of `specs` must be non-blank. The API rejected empty bullets
// before the schema existed, and an empty bullet is a data bug, not a style
// choice, so it has to survive the move to a generated schema. The pattern is
// the same `\S` used for the other free-text fields: at least one non-space.
func requireNonEmptySpecs(schema *jsonschema.Schema) error {
	product, ok := schema.Definitions["Product"]
	if !ok || product.Properties == nil {
		return fmt.Errorf("no Product definition in the generated schema")
	}
	specs, ok := product.Properties.Get("specs")
	if !ok || specs == nil {
		return fmt.Errorf("no specs property on the generated Product")
	}
	specs.Items = &jsonschema.Schema{Type: "string", Pattern: `\S`}
	return nil
}

// requireStorageRules applies the same idea to the storage tags: every entry is
// a non-blank code and the list cannot be empty when the field is present. A
// product with `storage: []` would be indistinguishable from one without the
// facet, which would make the filter silently skip it.
func requireStorageRules(schema *jsonschema.Schema) error {
	tags, ok := schema.Definitions["Tags"]
	if !ok || tags.Properties == nil {
		return fmt.Errorf("no Tags definition in the generated schema")
	}
	storage, ok := tags.Properties.Get("storage")
	if !ok || storage == nil {
		return fmt.Errorf("no storage property on the generated Tags")
	}
	storage.Items = &jsonschema.Schema{Type: "string", Pattern: `\S`}
	minItems := uint64(1)
	storage.MinItems = &minItems
	return nil
}
