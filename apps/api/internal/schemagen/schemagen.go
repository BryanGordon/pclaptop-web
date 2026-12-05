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
	ProductFile        = "product.schema.json"
	ProductInputFile   = "product-input.schema.json"
	ProductUpdateFile  = "product-update.schema.json"
	CategoryFile       = "category.schema.json"
	CategoryUpdateFile = "category-update.schema.json"
)

// Generate returns the JSON Schema documents for the catalogue, keyed by file
// name. The output is deterministic: the same structs always produce the same
// bytes, which is what makes the freshness check meaningful.
func Generate() (map[string][]byte, error) {
	product, err := document(&catalog.Product{})
	if err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}
	if err := requireNonEmptySpecs(product, "Product"); err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}
	if err := requireStorageRules(product, "Tags"); err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}
	if err := nullableAsAnyOf(product, "Image", "width", "height"); err != nil {
		return nil, fmt.Errorf("product schema: %w", err)
	}

	input, err := document(&catalog.NewProduct{})
	if err != nil {
		return nil, fmt.Errorf("product input schema: %w", err)
	}
	if err := requireNonEmptySpecs(input, "NewProduct"); err != nil {
		return nil, fmt.Errorf("product input schema: %w", err)
	}
	if err := requireStorageRules(input, "Tags"); err != nil {
		return nil, fmt.Errorf("product input schema: %w", err)
	}

	updateProduct, err := document(&catalog.UpdateProduct{})
	if err != nil {
		return nil, fmt.Errorf("product update schema: %w", err)
	}
	if err := requireNonEmptySpecs(updateProduct, "UpdateProduct"); err != nil {
		return nil, fmt.Errorf("product update schema: %w", err)
	}
	if err := requireStorageRules(updateProduct, "Tags"); err != nil {
		return nil, fmt.Errorf("product update schema: %w", err)
	}
	if err := nullableAsAnyOf(updateProduct, "UpdateProduct", "tags", "offerPrice"); err != nil {
		return nil, fmt.Errorf("product update schema: %w", err)
	}
	if err := requireAtLeastOneProperty(updateProduct, "UpdateProduct"); err != nil {
		return nil, fmt.Errorf("product update schema: %w", err)
	}

	category, err := document(&catalog.Category{})
	if err != nil {
		return nil, fmt.Errorf("category schema: %w", err)
	}
	if err := nullableAsAnyOf(category, "Image", "width", "height"); err != nil {
		return nil, fmt.Errorf("category schema: %w", err)
	}

	updateCategory, err := document(&catalog.UpdateCategory{})
	if err != nil {
		return nil, fmt.Errorf("category update schema: %w", err)
	}
	if err := nullableAsAnyOf(updateCategory, "UpdateCategory", "image"); err != nil {
		return nil, fmt.Errorf("category update schema: %w", err)
	}
	if err := requireAtLeastOneProperty(updateCategory, "UpdateCategory"); err != nil {
		return nil, fmt.Errorf("category update schema: %w", err)
	}

	productJSON, err := marshal(product)
	if err != nil {
		return nil, err
	}
	inputJSON, err := marshal(input)
	if err != nil {
		return nil, err
	}
	updateProductJSON, err := marshal(updateProduct)
	if err != nil {
		return nil, err
	}
	categoryJSON, err := marshal(category)
	if err != nil {
		return nil, err
	}
	updateCategoryJSON, err := marshal(updateCategory)
	if err != nil {
		return nil, err
	}

	return map[string][]byte{
		ProductFile:        productJSON,
		ProductInputFile:   inputJSON,
		ProductUpdateFile:  updateProductJSON,
		CategoryFile:       categoryJSON,
		CategoryUpdateFile: updateCategoryJSON,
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
func requireNonEmptySpecs(schema *jsonschema.Schema, definition string) error {
	product, ok := schema.Definitions[definition]
	if !ok || product.Properties == nil {
		return fmt.Errorf("no %s definition in the generated schema", definition)
	}
	specs, ok := product.Properties.Get("specs")
	if !ok || specs == nil {
		return fmt.Errorf("no specs property on the generated %s", definition)
	}
	specs.Items = &jsonschema.Schema{Type: "string", Pattern: `\S`}
	return nil
}

// nullableAsAnyOf rewrites the `oneOf` that a `nullable` tag produces into
// `anyOf`. Both accept the value or null — the branches cannot overlap — but the
// contract generator turns `anyOf` into a typed union and `oneOf` into an
// untyped refinement, which would erase the number type from the published
// client. It fails instead of silently leaving a field untyped.
func nullableAsAnyOf(schema *jsonschema.Schema, definition string, fields ...string) error {
	definitionSchema, ok := schema.Definitions[definition]
	if !ok || definitionSchema.Properties == nil {
		return fmt.Errorf("no %s definition in the generated schema", definition)
	}
	for _, field := range fields {
		property, ok := definitionSchema.Properties.Get(field)
		if !ok || property == nil || len(property.OneOf) == 0 {
			return fmt.Errorf("%s.%s is not the nullable property the schema expected", definition, field)
		}
		property.AnyOf = property.OneOf
		property.OneOf = nil
	}
	return nil
}

// requireAtLeastOneProperty makes an empty update body invalid. Every field of
// an update is optional, so without this rule `{}` would be a silent no-op that
// answers 200 with an unchanged resource; a client that meant to change
// something would never learn it sent nothing.
func requireAtLeastOneProperty(schema *jsonschema.Schema, definition string) error {
	definitionSchema, ok := schema.Definitions[definition]
	if !ok {
		return fmt.Errorf("no %s definition in the generated schema", definition)
	}
	minProperties := uint64(1)
	definitionSchema.MinProperties = &minProperties
	return nil
}

// requireStorageRules applies the same idea to the storage tags: every entry is
// a non-blank code and the list cannot be empty when the field is present. A
// product with `storage: []` would be indistinguishable from one without the
// facet, which would make the filter silently skip it.
func requireStorageRules(schema *jsonschema.Schema, definition string) error {
	tags, ok := schema.Definitions[definition]
	if !ok || tags.Properties == nil {
		return fmt.Errorf("no %s definition in the generated schema", definition)
	}
	storage, ok := tags.Properties.Get("storage")
	if !ok || storage == nil {
		return fmt.Errorf("no storage property on the generated %s", definition)
	}
	storage.Items = &jsonschema.Schema{Type: "string", Pattern: `\S`}
	minItems := uint64(1)
	storage.MinItems = &minItems
	return nil
}
