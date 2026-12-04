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
	"time"

	"pclaptop/api/internal/catalogschema"
)

// Image is a picture the storefront renders. Width and Height are optional
// because a URL-only source (a CMS media field, a CDN) cannot always report
// them, and the client can size the box on its own. When they are present they
// are a positive pixel count: nil means "unknown", and zero is not a size.
//
// The client never chooses them: a wrong value distorts the storefront, so the
// create body carries only the URL and its alt text and the server (or the
// media step that lands with the CMS) fills the dimensions.
type Image struct {
	URL    string `json:"url" jsonschema:"required,pattern=\\S"`
	Alt    string `json:"alt" jsonschema:"required,pattern=\\S"`
	Width  *int   `json:"width,omitempty" jsonschema:"nullable,exclusiveMinimum=0"`
	Height *int   `json:"height,omitempty" jsonschema:"nullable,exclusiveMinimum=0"`
}

// Price carries the amount next to its currency, so adding a second currency
// later never means a new field. Amount is in major units (1450 means 1450
// USD), the precision the catalogue shows today; a future database can store
// minor units and convert inside its own adapter.
type Price struct {
	Amount   float64 `json:"amount" jsonschema:"required,minimum=0"`
	Currency string  `json:"currency" jsonschema:"required,pattern=^[A-Z]{3}$"`
}

// Tags are the codes the API filters by. The storefront never renders them:
// they exist so a client can narrow a list without parsing the free text of
// Specs. Values are slug-like codes declared in the catalogue vocabulary
// (filters.json), so a new brand or a new GPU series is a data edit, not a code
// change.
type Tags struct {
	Brand     string   `json:"brand,omitempty" jsonschema:"pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	CPU       string   `json:"cpu,omitempty" jsonschema:"pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	GPUSeries string   `json:"gpuSeries,omitempty" jsonschema:"pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	RAM       string   `json:"ram,omitempty" jsonschema:"pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Storage   []string `json:"storage,omitempty"`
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
	// Tags narrow the catalogue; nil means the product has none of the facets.
	Tags *Tags `json:"tags,omitempty"`
	// CreatedAt feeds the "new" filter, which looks at the last 30 days.
	CreatedAt time.Time `json:"createdAt" jsonschema:"required"`
	// OnOffer and OfferPrice are the editorial offer of the moment. The filter
	// only reads OnOffer; OfferPrice is the price the storefront shows.
	OnOffer    bool   `json:"onOffer,omitempty"`
	OfferPrice *Price `json:"offerPrice,omitempty"`
}

// Validate reports the first rule the product breaks. It delegates to the
// generated JSON Schema so the server, the contract and any future write path
// enforce exactly the same rules; the error names the offending field as a JSON
// Pointer (for example `/price/currency`).
//
// Two rules are checked before the schema because a struct round-trip cannot
// express them: a zero `createdAt` and an explicitly empty `storage` list are
// both omitted when the struct is marshalled, so the schema would see a valid
// document. In JSON they are a missing required field and an empty array, which
// the schema does reject when the document arrives as bytes.
func (p Product) Validate() error {
	if p.CreatedAt.IsZero() {
		return fmt.Errorf("createdAt: must be a date")
	}
	if p.Tags != nil && p.Tags.Storage != nil && len(p.Tags.Storage) == 0 {
		return fmt.Errorf("tags/storage: must not be empty")
	}
	doc, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encoding product: %w", err)
	}
	return catalogschema.ValidateProduct(doc)
}
