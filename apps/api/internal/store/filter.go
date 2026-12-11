package store

import (
	"sort"
	"strings"

	"pclaptop/api/internal/catalog"
)

// MatchProduct reports whether a product satisfies every populated constraint of
// the filter. It lives next to the port, not inside one adapter, because the
// filtering semantics are part of the catalogue contract: a remote adapter must
// answer exactly like the JSON one.
func MatchProduct(p catalog.Product, filter ProductFilter) bool {
	if filter.Category != "" && p.Category != filter.Category {
		return false
	}

	brand, cpu, gpuSeries, ram := "", "", "", ""
	var storage []string
	if p.Tags != nil {
		brand = p.Tags.Brand
		cpu = p.Tags.CPU
		gpuSeries = p.Tags.GPUSeries
		ram = p.Tags.RAM
		storage = p.Tags.Storage
	}

	if !matchesOneOf(filter.Brands, brand) ||
		!matchesOneOf(filter.CPUs, cpu) ||
		!matchesOneOf(filter.GPUSeries, gpuSeries) ||
		!matchesOneOf(filter.RAM, ram) ||
		!matchesOneOfAny(filter.Storage, storage) {
		return false
	}

	if filter.Offer != nil && p.OnOffer != *filter.Offer {
		return false
	}
	if filter.CreatedAfter != nil && p.CreatedAt.Before(*filter.CreatedAfter) {
		return false
	}
	if filter.CreatedBefore != nil && !p.CreatedAt.Before(*filter.CreatedBefore) {
		return false
	}
	if filter.PriceMin != nil && p.Price.Amount < *filter.PriceMin {
		return false
	}
	if filter.PriceMax != nil && p.Price.Amount > *filter.PriceMax {
		return false
	}
	return true
}

// SortProducts applies the requested order after filtering. The empty sort and
// any value an adapter does not know keep the store's natural order; the HTTP
// layer rejects unknown values before they reach here.
func SortProducts(products []catalog.Product, order ProductSort) {
	switch order {
	case SortName:
		sort.SliceStable(products, func(i, j int) bool {
			return productNameLess(products[i], products[j])
		})
	case SortRecent:
		sort.SliceStable(products, func(i, j int) bool {
			left, right := products[i], products[j]
			if !left.CreatedAt.Equal(right.CreatedAt) {
				return left.CreatedAt.After(right.CreatedAt)
			}
			return productNameLess(left, right)
		})
	}
}

// productNameLess compares the visible model name case-insensitively and falls
// back to the slug so two products with the same name still have a stable order.
func productNameLess(left, right catalog.Product) bool {
	leftName := strings.ToLower(left.Model)
	rightName := strings.ToLower(right.Model)
	if leftName != rightName {
		return leftName < rightName
	}
	return left.Slug < right.Slug
}

// matchesOneOf reports whether value is one of the selected ones. An empty
// selection is not a constraint.
func matchesOneOf(selected []string, value string) bool {
	if len(selected) == 0 {
		return true
	}
	for _, candidate := range selected {
		if candidate == value {
			return true
		}
	}
	return false
}

// matchesOneOfAny is the same rule for a facet a product can repeat: any of the
// product's values is enough.
func matchesOneOfAny(selected, values []string) bool {
	if len(selected) == 0 {
		return true
	}
	for _, value := range values {
		if matchesOneOf(selected, value) {
			return true
		}
	}
	return false
}
