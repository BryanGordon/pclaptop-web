package catalog

import (
	"strings"
	"testing"
)

func TestFilterVocabularyValidate(t *testing.T) {
	tests := []struct {
		name       string
		vocabulary FilterVocabulary
		wantSub    string
	}{
		{name: "empty", vocabulary: FilterVocabulary{}},
		{
			name:       "valid",
			vocabulary: FilterVocabulary{Brand: []string{"asus", "hp"}, GPUSeries: []string{"20", "50"}},
		},
		{
			name:       "value with capitals",
			vocabulary: FilterVocabulary{Brand: []string{"Asus"}},
			wantSub:    `brand[0]: "Asus" is not a slug`,
		},
		{
			name:       "value with spaces",
			vocabulary: FilterVocabulary{RAM: []string{"16 GB"}},
			wantSub:    `ram[0]`,
		},
		{
			name:       "duplicate value",
			vocabulary: FilterVocabulary{Storage: []string{"1tb", "1tb"}},
			wantSub:    `duplicate value "1tb"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.vocabulary.Validate()
			if tt.wantSub == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("expected the error to mention %q, got %q", tt.wantSub, err.Error())
			}
		})
	}
}

func TestFilterVocabularyDeclares(t *testing.T) {
	vocabulary := FilterVocabulary{Brand: []string{"asus", "hp"}}

	if !vocabulary.Declares(FacetBrand, "asus") {
		t.Fatal("expected a declared value to be accepted")
	}
	if vocabulary.Declares(FacetBrand, "lenovo") {
		t.Fatal("expected an undeclared value to be rejected")
	}
	// A facet the vocabulary does not declare constrains nothing, so a
	// catalogue without filters.json still serves.
	if !vocabulary.Declares(FacetCPU, "qualcomm") {
		t.Fatal("expected an undeclared facet to accept any value")
	}
	if !vocabulary.Declares(FacetBrand, "asus") {
		t.Fatal("declared values must not depend on facet order")
	}
}

func TestFacets(t *testing.T) {
	want := []string{FacetBrand, FacetCPU, FacetGPUSeries, FacetRAM, FacetStorage}
	got := Facets()
	if len(got) != len(want) {
		t.Fatalf("expected %d facets, got %d", len(want), len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("facet %d: expected %q, got %q", i, want[i], got[i])
		}
	}
}
