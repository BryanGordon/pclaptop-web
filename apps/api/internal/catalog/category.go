package catalog

import (
	"encoding/json"
	"fmt"

	"pclaptop/api/internal/catalogschema"
)

// Category groups products: equipos, monitores, componentes, impresoras,
// repuestos. It exists as its own resource so the storefront can build a
// landing page per category without hardcoding the list.
type Category struct {
	Slug        string `json:"slug" jsonschema:"required,pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Label       string `json:"label" jsonschema:"required,pattern=\\S"`
	Description string `json:"description,omitempty"`
	// Image is the picture the home tiles render. Optional for the same reason
	// tags are: a category can exist before its media does, and the CMS is what
	// guarantees a published category has one.
	Image *Image `json:"image,omitempty"`
	// SortOrder places the category in menus; zero means "unset".
	SortOrder int `json:"sortOrder,omitempty" jsonschema:"minimum=0"`
}

// Validate reports the first rule the category breaks, delegating to the
// generated JSON Schema for the same reason Product.Validate does.
func (c Category) Validate() error {
	doc, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encoding category: %w", err)
	}
	return catalogschema.ValidateCategory(doc)
}
