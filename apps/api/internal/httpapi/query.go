package httpapi

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/catalogschema"
	"pclaptop/api/internal/store"
)

// newWindow is how far back the "new" filter looks. It lives here, next to the
// filter that uses it, so the store stays clock-free and testable.
const newWindow = 30 * 24 * time.Hour

// multiValueParams are the tag facets a client can repeat to select several
// values at once (OR). Every other parameter accepts a single value.
var multiValueParams = map[string]struct{}{
	catalog.FacetBrand:     {},
	catalog.FacetCPU:       {},
	catalog.FacetGPUSeries: {},
	catalog.FacetRAM:       {},
	catalog.FacetStorage:   {},
}

// parseProductQuery turns the URL query into a store filter. It enforces the
// endpoint's contract: only declared parameters, each with a value, repetition
// only where it means something, slugs for tags, numbers for prices and a known
// sort value.
//
// Semantics: AND across different facets, OR within one facet. The vocabulary
// check (a value the catalogue does not declare) runs afterwards, because it
// depends on the data rather than on the shape of the request.
func parseProductQuery(query url.Values, now time.Time) (store.ProductFilter, error) {
	var filter store.ProductFilter

	for name, values := range query {
		if _, ok := multiValueParams[name]; ok {
			for _, value := range values {
				if value == "" {
					return filter, fmt.Errorf("query parameter %q must not be empty", name)
				}
			}
			continue
		}
		switch name {
		case "category", "priceMin", "priceMax", "offer", "new", "sort":
			if len(values) > 1 {
				return filter, fmt.Errorf("query parameter %q must not be repeated", name)
			}
			if values[0] == "" {
				return filter, fmt.Errorf("query parameter %q must not be empty", name)
			}
		default:
			return filter, fmt.Errorf("unknown query parameter %q", name)
		}
	}

	if value, ok := query["category"]; ok {
		if !catalogschema.MatchesSlug(value[0]) {
			return filter, fmt.Errorf("category %q must be a slug", value[0])
		}
		filter.Category = value[0]
	}

	facets := []struct {
		name   string
		target *[]string
	}{
		{catalog.FacetBrand, &filter.Brands},
		{catalog.FacetCPU, &filter.CPUs},
		{catalog.FacetGPUSeries, &filter.GPUSeries},
		{catalog.FacetRAM, &filter.RAM},
		{catalog.FacetStorage, &filter.Storage},
	}
	for _, facet := range facets {
		for _, value := range query[facet.name] {
			if !catalogschema.MatchesSlug(value) {
				return filter, fmt.Errorf("%s %q must be a slug", facet.name, value)
			}
			*facet.target = append(*facet.target, value)
		}
	}

	if value, ok := query["priceMin"]; ok {
		amount, err := parseAmount("priceMin", value[0])
		if err != nil {
			return filter, err
		}
		filter.PriceMin = &amount
	}
	if value, ok := query["priceMax"]; ok {
		amount, err := parseAmount("priceMax", value[0])
		if err != nil {
			return filter, err
		}
		filter.PriceMax = &amount
	}
	if filter.PriceMin != nil && filter.PriceMax != nil && *filter.PriceMin > *filter.PriceMax {
		return filter, fmt.Errorf("query parameter %q must not be greater than %q", "priceMin", "priceMax")
	}

	if value, ok := query["offer"]; ok {
		offer, err := parseFlag("offer", value[0])
		if err != nil {
			return filter, err
		}
		filter.Offer = &offer
	}

	if value, ok := query["new"]; ok {
		fresh, err := parseFlag("new", value[0])
		if err != nil {
			return filter, err
		}
		cutoff := now.Add(-newWindow)
		if fresh {
			filter.CreatedAfter = &cutoff
		} else {
			filter.CreatedBefore = &cutoff
		}
	}

	if value, ok := query["sort"]; ok {
		switch store.ProductSort(value[0]) {
		case store.SortName:
			filter.Sort = store.SortName
		case store.SortRecent:
			filter.Sort = store.SortRecent
		default:
			return filter, fmt.Errorf("query parameter %q must be %q or %q", "sort", store.SortName, store.SortRecent)
		}
	}

	return filter, nil
}

// rejectUndeclaredValues rejects a value the catalogue does not declare. A facet the
// vocabulary leaves undeclared constrains nothing, so a catalogue without
// filters.json still works.
func rejectUndeclaredValues(filter store.ProductFilter, vocabulary catalog.FilterVocabulary) error {
	checks := []struct {
		facet  string
		values []string
	}{
		{catalog.FacetBrand, filter.Brands},
		{catalog.FacetCPU, filter.CPUs},
		{catalog.FacetGPUSeries, filter.GPUSeries},
		{catalog.FacetRAM, filter.RAM},
		{catalog.FacetStorage, filter.Storage},
	}
	for _, check := range checks {
		for _, value := range check.values {
			if !vocabulary.Declares(check.facet, value) {
				return fmt.Errorf("%s %q is not a declared value", check.facet, value)
			}
		}
	}
	return nil
}

func parseAmount(name, raw string) (float64, error) {
	amount, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("query parameter %q must be a number", name)
	}
	if amount < 0 {
		return 0, fmt.Errorf("query parameter %q must not be negative", name)
	}
	return amount, nil
}

func parseFlag(name, raw string) (bool, error) {
	switch raw {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("query parameter %q must be true or false", name)
	}
}
