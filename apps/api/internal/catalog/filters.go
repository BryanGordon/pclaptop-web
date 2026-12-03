package catalog

import (
	"fmt"

	"pclaptop/api/internal/catalogschema"
)

// Facet names. They are the only part of the filtering vocabulary that lives in
// code: the accepted values come from the catalogue data (filters.json), so the
// CMS can add a brand or a GPU series without a deploy.
const (
	FacetBrand     = "brand"
	FacetCPU       = "cpu"
	FacetGPUSeries = "gpuSeries"
	FacetRAM       = "ram"
	FacetStorage   = "storage"
)

// Facets lists the filterable tag facets in the order the API documents them.
func Facets() []string {
	return []string{FacetBrand, FacetCPU, FacetGPUSeries, FacetRAM, FacetStorage}
}

// FilterVocabulary is the catalogue's declared filtering vocabulary: the values
// every tag facet accepts. It is data, not code, because the user creates the
// tags in the CMS and a new value must never require a deploy.
//
// A facet with no declared values does not constrain anything: the API still
// validates the slug shape of the value but cannot call it a typo. That is the
// behaviour of a catalogue that has not declared its vocabulary yet.
type FilterVocabulary struct {
	Brand     []string `json:"brand,omitempty"`
	CPU       []string `json:"cpu,omitempty"`
	GPUSeries []string `json:"gpuSeries,omitempty"`
	RAM       []string `json:"ram,omitempty"`
	Storage   []string `json:"storage,omitempty"`
}

// Values returns the declared values of one facet, or nil when the facet is not
// declared. Callers must not mutate the returned slice.
func (v FilterVocabulary) Values(facet string) []string {
	switch facet {
	case FacetBrand:
		return v.Brand
	case FacetCPU:
		return v.CPU
	case FacetGPUSeries:
		return v.GPUSeries
	case FacetRAM:
		return v.RAM
	case FacetStorage:
		return v.Storage
	default:
		return nil
	}
}

// Declares reports whether value is an accepted value of facet. An undeclared
// facet accepts any value, so a missing filters.json degrades to shape-only
// validation instead of rejecting the whole catalogue.
func (v FilterVocabulary) Declares(facet, value string) bool {
	values := v.Values(facet)
	if len(values) == 0 {
		return true
	}
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// Validate checks the vocabulary itself: every declared value is a slug and no
// facet repeats a value. A duplicated or malformed value would make the query
// validation ambiguous.
func (v FilterVocabulary) Validate() error {
	for _, facet := range Facets() {
		seen := make(map[string]struct{})
		for i, value := range v.Values(facet) {
			if !catalogschema.MatchesSlug(value) {
				return fmt.Errorf("%s[%d]: %q is not a slug", facet, i, value)
			}
			if _, exists := seen[value]; exists {
				return fmt.Errorf("%s[%d]: duplicate value %q", facet, i, value)
			}
			seen[value] = struct{}{}
		}
	}
	return nil
}
