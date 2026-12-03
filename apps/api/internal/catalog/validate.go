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

// ValidateProducts checks every product and the rules that link the lists:
// slugs are unique, every product points at a category that exists and every tag
// it declares belongs to the catalogue vocabulary. A catalogue that references a
// category nobody declared would render a product with no landing page, and a
// tag nobody declared would make a filter silently skip the product, so both are
// rejected at load time instead of at request time.
func ValidateProducts(products []Product, categories []Category, vocabulary FilterVocabulary) error {
	seen := make(map[string]struct{}, len(products))
	for i, p := range products {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("products[%d] (%s): %w", i, p.Slug, err)
		}
		if _, exists := seen[p.Slug]; exists {
			return fmt.Errorf("products[%d] (%s): duplicate slug", i, p.Slug)
		}
		seen[p.Slug] = struct{}{}
		if err := ValidateProductAgainst(p, categories, vocabulary); err != nil {
			return fmt.Errorf("products[%d] (%s): %w", i, p.Slug, err)
		}
	}
	return nil
}

// ValidateProductAgainst checks the rules one product satisfies against the rest
// of the catalogue, without caring about its position in a list: its category is
// declared and every tag belongs to the vocabulary. The create path uses it, and
// the loader adds slug uniqueness on top.
//
// The messages name the offending value directly because they reach the client
// as an error body, not a file dump.
func ValidateProductAgainst(p Product, categories []Category, vocabulary FilterVocabulary) error {
	declared := false
	for _, category := range categories {
		if category.Slug == p.Category {
			declared = true
			break
		}
	}
	if !declared {
		return fmt.Errorf("category %q does not exist", p.Category)
	}

	if p.Tags == nil {
		return nil
	}
	single := []struct {
		facet string
		value string
	}{
		{FacetBrand, p.Tags.Brand},
		{FacetCPU, p.Tags.CPU},
		{FacetGPUSeries, p.Tags.GPUSeries},
		{FacetRAM, p.Tags.RAM},
	}
	for _, tag := range single {
		if tag.value == "" {
			continue
		}
		if !vocabulary.Declares(tag.facet, tag.value) {
			return undeclared(tag.facet, tag.value)
		}
	}
	for _, value := range p.Tags.Storage {
		if !vocabulary.Declares(FacetStorage, value) {
			return undeclared(FacetStorage, value)
		}
	}
	return nil
}

// undeclared builds the one message both the loader and the create path use, so
// a client sees the same wording whichever way the value arrived. It names the
// field and the value — the only thing the caller can act on — and never the
// vocabulary behind it.
func undeclared(facet, value string) error {
	return fmt.Errorf("%s %q is not a declared value", facet, value)
}
