package catalog

import (
	"strings"
	"testing"
)

func validProduct() Product {
	return Product{
		Slug:     "asus-tuf-a15",
		Model:    "Asus TUF A15",
		Category: "equipos",
		Price:    Price{Amount: 1450, Currency: "USD"},
		Specs:    []string{"AMD Ryzen 7 7435HS", "8GB RAM"},
		Image:    Image{URL: "/media/pcs/tuf.webp", Alt: "Laptop Asus TUF A15"},
	}
}

func validCategory() Category {
	return Category{Slug: "equipos", Label: "Equipos", Description: "Laptops y desktops."}
}

func TestProductValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Product)
		wantSub string // substring expected in the error; empty means valid
	}{
		{name: "valid", mutate: func(*Product) {}},
		{name: "valid without optional price decimals", mutate: func(p *Product) { p.Price.Amount = 0 }},
		{name: "empty slug", mutate: func(p *Product) { p.Slug = "" }, wantSub: "slug"},
		{name: "slug with capitals", mutate: func(p *Product) { p.Slug = "Asus-TUF" }, wantSub: "slug"},
		{name: "slug with spaces", mutate: func(p *Product) { p.Slug = "asus tuf" }, wantSub: "slug"},
		{name: "slug with trailing dash", mutate: func(p *Product) { p.Slug = "asus-" }, wantSub: "slug"},
		{name: "empty model", mutate: func(p *Product) { p.Model = "" }, wantSub: "model"},
		{name: "model only spaces", mutate: func(p *Product) { p.Model = "   " }, wantSub: "model"},
		{name: "empty category", mutate: func(p *Product) { p.Category = "" }, wantSub: "category"},
		{name: "negative price", mutate: func(p *Product) { p.Price.Amount = -1 }, wantSub: "price"},
		{name: "missing currency", mutate: func(p *Product) { p.Price.Currency = "" }, wantSub: "currency"},
		{name: "lowercase currency", mutate: func(p *Product) { p.Price.Currency = "usd" }, wantSub: "currency"},
		{name: "long currency", mutate: func(p *Product) { p.Price.Currency = "USDT" }, wantSub: "currency"},
		{name: "no specs", mutate: func(p *Product) { p.Specs = nil }, wantSub: "specs"},
		{name: "empty spec entry", mutate: func(p *Product) { p.Specs = []string{"8GB RAM", " "} }, wantSub: "/specs/1"},
		{name: "missing image url", mutate: func(p *Product) { p.Image.URL = "" }, wantSub: "/image/url"},
		{name: "missing image alt", mutate: func(p *Product) { p.Image.Alt = "" }, wantSub: "/image/alt"},
		{name: "negative image width", mutate: func(p *Product) { p.Image.Width = -10 }, wantSub: "/image/width"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validProduct()
			tt.mutate(&p)
			err := p.Validate()
			if tt.wantSub == "" {
				if err != nil {
					t.Fatalf("expected valid, got error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("expected error to mention %q, got %q", tt.wantSub, err.Error())
			}
		})
	}
}

func TestCategoryValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Category)
		wantSub string
	}{
		{name: "valid", mutate: func(*Category) {}},
		{name: "valid without description", mutate: func(c *Category) { c.Description = "" }},
		{name: "empty slug", mutate: func(c *Category) { c.Slug = "" }, wantSub: "slug"},
		{name: "slug with capitals", mutate: func(c *Category) { c.Slug = "Equipos" }, wantSub: "slug"},
		{name: "empty label", mutate: func(c *Category) { c.Label = "  " }, wantSub: "label"},
		{name: "negative sort order", mutate: func(c *Category) { c.SortOrder = -1 }, wantSub: "sortOrder"},
		{name: "image without alt", mutate: func(c *Category) { c.Image = &Image{URL: "/media/x.webp"} }, wantSub: "/image/alt"},
		{name: "image without url", mutate: func(c *Category) { c.Image = &Image{Alt: "Monitor"} }, wantSub: "/image/url"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validCategory()
			c.Image = &Image{URL: "/media/monitores/m.webp", Alt: "Monitor"}
			tt.mutate(&c)
			err := c.Validate()
			if tt.wantSub == "" {
				if err != nil {
					t.Fatalf("expected valid, got error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("expected error to mention %q, got %q", tt.wantSub, err.Error())
			}
		})
	}
}

func TestValidateCategoriesRejectsDuplicates(t *testing.T) {
	a := validCategory()
	b := validCategory()
	err := ValidateCategories([]Category{a, b})
	if err == nil {
		t.Fatal("expected a duplicate error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected the error to mention the duplicate, got %q", err.Error())
	}
}

func TestValidateCategoriesReportsPosition(t *testing.T) {
	c := validCategory()
	c.Slug = "Nope"
	err := ValidateCategories([]Category{validCategory(), c})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "categories[1]") {
		t.Fatalf("expected the error to point at categories[1], got %q", err.Error())
	}
}

func TestValidateProductsChecksCatalogueConsistency(t *testing.T) {
	categories := []Category{validCategory()}

	t.Run("accepts a product whose category exists", func(t *testing.T) {
		if err := ValidateProducts([]Product{validProduct()}, categories); err != nil {
			t.Fatalf("expected valid, got %v", err)
		}
	})

	t.Run("rejects an unknown category", func(t *testing.T) {
		p := validProduct()
		p.Category = "monitores"
		err := ValidateProducts([]Product{p}, categories)
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
		if !strings.Contains(err.Error(), "monitores") {
			t.Fatalf("expected the error to name the missing category, got %q", err.Error())
		}
	})

	t.Run("rejects duplicate slugs", func(t *testing.T) {
		a := validProduct()
		b := validProduct()
		b.Model = "Otro modelo"
		err := ValidateProducts([]Product{a, b}, categories)
		if err == nil {
			t.Fatal("expected a duplicate error, got nil")
		}
		if !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("expected a duplicate error, got %q", err.Error())
		}
	})

	t.Run("reports the position of an invalid product", func(t *testing.T) {
		bad := validProduct()
		bad.Slug = "Bad Slug"
		err := ValidateProducts([]Product{validProduct(), bad}, categories)
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
		if !strings.Contains(err.Error(), "products[1]") {
			t.Fatalf("expected the error to point at products[1], got %q", err.Error())
		}
	})
}
