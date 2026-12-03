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
		if err := validateTags(i, p, vocabulary); err != nil {
			return err
		}
	}
	return nil
}

// validateTags enforces the only rule the generated schema cannot express about
// tags: the value must exist in the catalogue vocabulary. Shape (a slug) is the
// schema's job, so this only runs once the document is structurally valid.
func validateTags(index int, p Product, vocabulary FilterVocabulary) error {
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
			return fmt.Errorf("products[%d] (%s): %s %q is not declared in the filter vocabulary", index, p.Slug, tag.facet, tag.value)
		}
	}
	for _, value := range p.Tags.Storage {
		if !vocabulary.Declares(FacetStorage, value) {
			return fmt.Errorf("products[%d] (%s): %s %q is not declared in the filter vocabulary", index, p.Slug, FacetStorage, value)
		}
	}
	return nil
}
