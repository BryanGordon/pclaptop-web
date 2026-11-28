// Package catalog is the product catalogue domain: the shapes the API serves
// and the rules their data has to satisfy, with no knowledge of where that data
// comes from. A JSON file today, Supabase or a CMS tomorrow — these rules stay.
//
// The struct tags are the single source of truth for the wire shape:
// cmd/gen-schema reflects them into JSON Schema, the API validates loaded data
// against that same schema (internal/catalogschema) and packages/contracts
// generates its zod from it. A field rule is declared here, once. Only the rules
// that span documents — unique slugs, an existing category — live in validate.go,
// because no schema can express them.
package catalog

import (
	"encoding/json"
	"fmt"

	"pclaptop/api/internal/catalogschema"
)

// Image is a picture the storefront renders. Width and Height are optional
// because a URL-only source (a CMS media field, a CDN) cannot always report
// them, and the client can size the box on its own.
type Image struct {
	URL    string `json:"url" jsonschema:"required,pattern=\\S"`
	Alt    string `json:"alt" jsonschema:"required,pattern=\\S"`
	Width  int    `json:"width,omitempty" jsonschema:"minimum=0"`
	Height int    `json:"height,omitempty" jsonschema:"minimum=0"`
}

// Price carries the amount next to its currency, so adding a second currency
// later never means a new field. Amount is in major units (1450 means 1450
// USD), the precision the catalogue shows today; a future database can store
// minor units and convert inside its own adapter.
type Price struct {
	Amount   float64 `json:"amount" jsonschema:"required,minimum=0"`
	Currency string  `json:"currency" jsonschema:"required,pattern=^[A-Z]{3}$"`
}

// Product is one sellable item: a laptop, a monitor, a part. Category holds the
// slug of the category it belongs to, not a copy of it.
type Product struct {
	Slug     string   `json:"slug" jsonschema:"required,pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Model    string   `json:"model" jsonschema:"required,pattern=\\S"`
	Category string   `json:"category" jsonschema:"required,pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Price    Price    `json:"price" jsonschema:"required"`
	Specs    []string `json:"specs" jsonschema:"required,minItems=1"`
	Image    Image    `json:"image" jsonschema:"required"`
}

// Validate reports the first rule the product breaks. It delegates to the
// generated JSON Schema so the server, the contract and any future write path
// enforce exactly the same rules; the error names the offending field as a JSON
// Pointer (for example `/price/currency`).
func (p Product) Validate() error {
	doc, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encoding product: %w", err)
	}
	return catalogschema.ValidateProduct(doc)
}
