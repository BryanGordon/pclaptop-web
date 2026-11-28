package catalog

import "fmt"

// ValidateCategories checks every entry on its own and then the rules that only
// exist across the list: slugs must be unique, because they are the key the
// storefront and the API look categories up by.
func ValidateCategories(categories []Category) error {
	seen := make(map[string]struct{}, len(categories))
	for i, c := range categories {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("categories[%d] (%s): %w", i, c.Slug, err)
		}
		if _, exists := seen[c.Slug]; exists {
			return fmt.Errorf("categories[%d]: duplicate slug %q", i, c.Slug)
		}
		seen[c.Slug] = struct{}{}
	}
	return nil
}

// ValidateProducts checks every product and the rules that link the two lists:
// slugs are unique and every product points at a category that exists. A
// catalogue that references a category nobody declared would render a product
// with no landing page, so it is rejected at load time instead of at request
// time.
func ValidateProducts(products []Product, categories []Category) error {
	known := make(map[string]struct{}, len(categories))
	for _, c := range categories {
		known[c.Slug] = struct{}{}
	}

	seen := make(map[string]struct{}, len(products))
	for i, p := range products {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("products[%d] (%s): %w", i, p.Slug, err)
		}
		if _, exists := seen[p.Slug]; exists {
			return fmt.Errorf("products[%d] (%s): duplicate slug", i, p.Slug)
		}
		seen[p.Slug] = struct{}{}
		if _, ok := known[p.Category]; !ok {
			return fmt.Errorf("products[%d] (%s): category %q is not declared in categories", i, p.Slug, p.Category)
		}
	}
	return nil
}
