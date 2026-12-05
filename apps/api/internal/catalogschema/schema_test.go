package catalogschema

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// A product document that satisfies every rule. Each case below changes one
// thing, so a failure names the rule that stopped working.
const validProduct = `{
  "slug": "asus-tuf-a15",
  "model": "Asus TUF A15",
  "category": "equipos",
  "price": {"amount": 1450, "currency": "USD"},
  "specs": ["AMD Ryzen 7 7435HS", "8GB RAM"],
  "image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15"},
  "tags": {"brand": "asus", "cpu": "amd", "gpuSeries": "30", "ram": "8", "storage": ["512gb"]},
  "createdAt": "2026-12-01T00:00:00Z"
}`

const validCategory = `{
  "slug": "monitores",
  "label": "Monitores",
  "description": "Pantallas de escritorio."
}`

func TestValidateProduct(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string // substring expected in the error; empty means valid
	}{
		{name: "valid", doc: validProduct},
		{name: "valid with zero amount", doc: strings.Replace(validProduct, `"amount": 1450`, `"amount": 0`, 1)},
		{
			name: "image dimensions are optional",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop Asus TUF A15", "width": 1024, "height": 768`, 1),
		},
		{
			name: "image dimensions accept null",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop Asus TUF A15", "width": null, "height": null`, 1),
		},
		{
			name: "zero image width is not a size",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop Asus TUF A15", "width": 0`, 1),
			want: "/image/width",
		},
		{
			name: "negative zero image width is not a size",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop Asus TUF A15", "width": -0`, 1),
			want: "/image/width",
		},
		{
			name: "negative image height",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop Asus TUF A15", "height": -5`, 1),
			want: "/image/height",
		},
		{
			name: "missing model",
			doc:  strings.Replace(validProduct, `"model": "Asus TUF A15",`, "", 1),
			want: "model",
		},
		{
			name: "blank model",
			doc:  strings.Replace(validProduct, `"model": "Asus TUF A15"`, `"model": "   "`, 1),
			want: "/model",
		},
		{
			name: "slug with capitals",
			doc:  strings.Replace(validProduct, `"slug": "asus-tuf-a15"`, `"slug": "Asus-TUF"`, 1),
			want: "/slug",
		},
		{
			name: "slug with trailing dash",
			doc:  strings.Replace(validProduct, `"slug": "asus-tuf-a15"`, `"slug": "asus-"`, 1),
			want: "/slug",
		},
		{
			name: "category is not a slug",
			doc:  strings.Replace(validProduct, `"category": "equipos"`, `"category": "Equipos"`, 1),
			want: "/category",
		},
		{
			name: "negative amount",
			doc:  strings.Replace(validProduct, `"amount": 1450`, `"amount": -1`, 1),
			want: "/price/amount",
		},
		{
			name: "lowercase currency",
			doc:  strings.Replace(validProduct, `"currency": "USD"`, `"currency": "usd"`, 1),
			want: "/price/currency",
		},
		{
			name: "four-letter currency",
			doc:  strings.Replace(validProduct, `"currency": "USD"`, `"currency": "USDT"`, 1),
			want: "/price/currency",
		},
		{
			name: "no specs",
			doc:  strings.Replace(validProduct, `"specs": ["AMD Ryzen 7 7435HS", "8GB RAM"]`, `"specs": []`, 1),
			want: "/specs",
		},
		{
			name: "empty spec entry",
			doc:  strings.Replace(validProduct, `"8GB RAM"`, `"  "`, 1),
			want: "/specs/1",
		},
		{
			name: "missing image url",
			doc:  strings.Replace(validProduct, `"url": "/media/pcs/tuf.webp"`, `"url": ""`, 1),
			want: "/image/url",
		},
		{
			name: "missing image alt",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": ""`, 1),
			want: "/image/alt",
		},
		{
			name: "negative image width",
			doc:  strings.Replace(validProduct, `"alt": "Laptop Asus TUF A15"`, `"alt": "Laptop", "width": -10`, 1),
			want: "/image/width",
		},
		{
			name: "unknown field",
			doc:  strings.Replace(validProduct, `"slug": "asus-tuf-a15"`, `"slug": "asus-tuf-a15", "featured": true`, 1),
			want: "featured",
		},
		{
			name: "missing createdAt",
			doc: strings.Replace(validProduct, `,
  "createdAt": "2026-12-01T00:00:00Z"`, ``, 1),
			want: "createdAt",
		},
		{
			name: "createdAt is not a date",
			doc:  strings.Replace(validProduct, `"2026-12-01T00:00:00Z"`, `"ayer"`, 1),
			want: "createdAt",
		},
		{
			name: "tag with capitals",
			doc:  strings.Replace(validProduct, `"brand": "asus"`, `"brand": "Asus"`, 1),
			want: "tags/brand",
		},
		{
			name: "blank storage entry",
			doc:  strings.Replace(validProduct, `"512gb"`, `" "`, 1),
			want: "tags/storage/0",
		},
		{
			name: "empty storage list",
			doc:  strings.Replace(validProduct, `"storage": ["512gb"]`, `"storage": []`, 1),
			want: "tags/storage",
		},
		{
			name: "unknown tag facet",
			doc:  strings.Replace(validProduct, `"brand": "asus"`, `"brand": "asus", "color": "red"`, 1),
			want: "color",
		},
		{
			name: "offer without price is allowed",
			doc:  strings.Replace(validProduct, `"createdAt"`, `"onOffer": true, "createdAt"`, 1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateProduct([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error mentioning %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
		})
	}
}

func TestMatchesSlug(t *testing.T) {
	cases := map[string]bool{
		"monitores":         true,
		"tarjetas-graficas": true,
		"a1":                true,
		"Tarjetas":          false,
		"tarjetas graficas": false,
		"tarjetas_graficas": false,
		"-monitores":        false,
		"monitores-":        false,
	}
	for slug, want := range cases {
		if got := MatchesSlug(slug); got != want {
			t.Errorf("MatchesSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}

func TestValidateCategory(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{name: "valid", doc: validCategory},
		{name: "valid without optional fields", doc: `{"slug": "repuestos", "label": "Repuestos"}`},
		{
			name: "slug with capitals",
			doc:  strings.Replace(validCategory, `"slug": "monitores"`, `"slug": "Monitores"`, 1),
			want: "/slug",
		},
		{
			name: "blank label",
			doc:  strings.Replace(validCategory, `"label": "Monitores"`, `"label": " "`, 1),
			want: "/label",
		},
		{
			name: "sortOrder is not part of the contract",
			doc:  strings.Replace(validCategory, `"description": "Pantallas de escritorio."`, `"description": "Pantallas de escritorio.", "sortOrder": 2`, 1),
			want: "sortOrder",
		},
		{
			name: "valid with an image",
			doc:  strings.Replace(validCategory, `"label": "Monitores"`, `"label": "Monitores", "image": {"url": "/media/monitores/m.webp", "alt": "Monitor"}`, 1),
		},
		{
			name: "image without alt",
			doc:  strings.Replace(validCategory, `"label": "Monitores"`, `"label": "Monitores", "image": {"url": "/media/monitores/m.webp"}`, 1),
			want: "alt",
		},
		{
			name: "unknown field",
			doc:  strings.Replace(validCategory, `"slug": "monitores"`, `"slug": "monitores", "color": "red"`, 1),
			want: "color",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateCategory([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error mentioning %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
		})
	}
}

func TestSchemasDeclareDraft2020_12(t *testing.T) {
	for name, schema := range map[string][]byte{
		"product":         ProductSchema(),
		"product-input":   ProductInputSchema(),
		"product-update":  ProductUpdateSchema(),
		"category":        CategorySchema(),
		"category-update": CategoryUpdateSchema(),
	} {
		if !strings.Contains(string(schema), `"https://json-schema.org/draft/2020-12/schema"`) {
			t.Fatalf("%s schema does not declare Draft 2020-12", name)
		}
	}
}

// validNewProduct is the POST body: the entity document without the field the
// server stamps.
const validNewProduct = `{
  "slug": "asus-tuf-a15",
  "model": "Asus TUF A15",
  "category": "equipos",
  "price": {"amount": 1450, "currency": "USD"},
  "specs": ["AMD Ryzen 7 7435HS", "8GB RAM"],
  "image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15"},
  "tags": {"brand": "asus", "cpu": "amd", "gpuSeries": "30", "ram": "8", "storage": ["512gb"]}
}`

func TestValidateNewProduct(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string // substring expected in the error; empty means valid
	}{
		{name: "valid", doc: validNewProduct},
		{name: "without optional fields", doc: `{
			"slug": "monitor-27",
			"model": "Monitor 27",
			"category": "monitores",
			"price": {"amount": 220, "currency": "USD"},
			"specs": ["27 pulgadas"],
			"image": {"url": "/media/monitores/m.webp", "alt": "Monitor 27"}
		}`},
		{
			name: "createdAt is not the client's to send",
			doc:  strings.Replace(validNewProduct, `"category": "equipos",`, `"category": "equipos", "createdAt": "2026-12-01T00:00:00Z",`, 1),
			want: "createdAt",
		},
		{
			name: "missing slug",
			doc:  strings.Replace(validNewProduct, `"slug": "asus-tuf-a15",`, ``, 1),
			want: "slug",
		},
		{
			name: "empty storage list",
			doc:  strings.Replace(validNewProduct, `"storage": ["512gb"]`, `"storage": []`, 1),
			want: "tags/storage",
		},
		{
			name: "blank spec entry",
			doc:  strings.Replace(validNewProduct, `"8GB RAM"`, `"  "`, 1),
			want: "/specs/1",
		},
		{
			name: "image dimensions are not the client's to send",
			doc:  strings.Replace(validNewProduct, `"image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15"}`, `"image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15", "width": 1024}`, 1),
			want: "width",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateNewProduct([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error mentioning %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
		})
	}
}

// TestProductInputIsTheEntityMinusServerOwnedFields keeps the two documents in
// step: the request body is the entity with only the fields the server owns
// removed (the creation date and the image dimensions). Adding a field to one
// struct and forgetting the other fails here instead of letting the published
// contract drift.
func TestProductInputIsTheEntityMinusServerOwnedFields(t *testing.T) {
	entity := definitionProperties(t, ProductSchema(), "Product")
	input := definitionProperties(t, ProductInputSchema(), "NewProduct")

	if _, ok := input["createdAt"]; ok {
		t.Fatal("the input schema must not accept createdAt")
	}
	delete(entity, "createdAt")
	delete(entity, "image")
	delete(input, "image")

	if !reflect.DeepEqual(entity, input) {
		t.Fatalf("input fields differ from the entity:\n entity: %v\n input:  %v", sortedKeys(entity), sortedKeys(input))
	}

	entityImage := definitionProperties(t, ProductSchema(), "Image")
	inputImage := definitionProperties(t, ProductInputSchema(), "NewImage")
	for _, field := range []string{"width", "height"} {
		if _, ok := inputImage[field]; ok {
			t.Fatalf("the input image must not accept %s", field)
		}
		delete(entityImage, field)
	}
	if !reflect.DeepEqual(entityImage, inputImage) {
		t.Fatalf("input image fields differ from the entity:\n entity: %v\n input:  %v", sortedKeys(entityImage), sortedKeys(inputImage))
	}
}

func definitionProperties(t *testing.T, document []byte, definition string) map[string]json.RawMessage {
	t.Helper()
	var parsed struct {
		Defs map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatalf("parsing the %s schema: %v", definition, err)
	}
	props, ok := parsed.Defs[definition]
	if !ok {
		t.Fatalf("no %s definition in its own schema", definition)
	}
	return props.Properties
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// TestValidateUpdateProduct pins the PATCH contract: every mutable field is
// optional, the server-owned ones are rejected, and an empty patch is a client
// error instead of a silent no-op.
func TestValidateUpdateProduct(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string // substring expected in the error; empty means valid
	}{
		{name: "one field", doc: `{"model": "Monitor 27"}`},
		{name: "price amount only", doc: `{"price": {"amount": 200}}`},
		{name: "on offer false", doc: `{"onOffer": false}`},
		{name: "tags null clears them", doc: `{"tags": null}`},
		{name: "offer price null clears it", doc: `{"offerPrice": null}`},
		{name: "offer price full", doc: `{"offerPrice": {"amount": 100, "currency": "USD"}}`},
		{name: "image url and alt", doc: `{"image": {"url": "/media/m.webp", "alt": "Monitor"}}`},
		{
			name: "empty patch is not a no-op",
			doc:  `{}`,
			want: "minProperties",
		},
		{
			name: "slug is the resource key",
			doc:  `{"slug": "monitor-27"}`,
			want: "slug",
		},
		{
			name: "currency is fixed",
			doc:  `{"price": {"amount": 1, "currency": "USD"}}`,
			want: "currency",
		},
		{
			name: "price without amount",
			doc:  `{"price": {}}`,
			want: "amount",
		},
		{
			name: "negative amount",
			doc:  `{"price": {"amount": -1}}`,
			want: "/price/amount",
		},
		{
			name: "createdAt is server-owned",
			doc:  `{"createdAt": "2026-12-01T00:00:00Z"}`,
			want: "createdAt",
		},
		{
			name: "image dimensions are server-owned",
			doc:  `{"image": {"url": "/media/m.webp", "alt": "Monitor", "width": 800}}`,
			want: "width",
		},
		{
			name: "empty specs",
			doc:  `{"specs": []}`,
			want: "specs",
		},
		{
			name: "blank spec entry",
			doc:  `{"specs": ["  "]} `,
			want: "/specs/0",
		},
		{
			name: "empty storage list",
			doc:  `{"tags": {"storage": []}}`,
			want: "tags/storage",
		},
		{
			name: "unknown tag facet",
			doc:  `{"tags": {"color": "red"}}`,
			want: "color",
		},
		{
			name: "unknown field",
			doc:  `{"featured": true}`,
			want: "featured",
		},
		{
			name: "blank model",
			doc:  `{"model": "   "}`,
			want: "/model",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUpdateProduct([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error mentioning %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
		})
	}
}

// TestValidateUpdateCategory mirrors the product rules for the smaller resource:
// label, description and image are mutable, the slug is not, and an empty patch
// is rejected.
func TestValidateUpdateCategory(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{name: "label", doc: `{"label": "Monitores"}`},
		{name: "empty description clears it", doc: `{"description": ""}`},
		{name: "image", doc: `{"image": {"url": "/media/m.webp", "alt": "Monitor"}}`},
		{name: "image null clears it", doc: `{"image": null}`},
		{name: "empty patch is not a no-op", doc: `{}`, want: "minProperties"},
		{name: "slug is the resource key", doc: `{"slug": "monitores"}`, want: "slug"},
		{name: "blank label", doc: `{"label": "  "}`, want: "/label"},
		{name: "image without alt", doc: `{"image": {"url": "/media/m.webp"}}`, want: "alt"},
		{name: "unknown field", doc: `{"sortOrder": 2}`, want: "sortOrder"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUpdateCategory([]byte(tt.doc))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error mentioning %q, got nil", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
		})
	}
}

// TestUpdateProductCarriesTheMutableFieldsOnly pins the field set against the
// stored entity: the update body is the product minus the slug (path), the
// creation date and the price currency, which the client does not own. Only the
// property names are compared; the update wraps the clearable objects in an
// anyOf to allow an explicit null.
func TestUpdateProductCarriesTheMutableFieldsOnly(t *testing.T) {
	entity := propertyNames(t, ProductSchema(), "Product")
	update := propertyNames(t, ProductUpdateSchema(), "UpdateProduct")

	for _, forbidden := range []string{"slug", "createdAt"} {
		if contains(update, forbidden) {
			t.Fatalf("the update body must not accept %s", forbidden)
		}
	}
	if !contains(update, "price") {
		t.Fatal("the update body must accept price")
	}

	// The mutable fields are exactly the entity's minus the forbidden ones and
	// price, whose update shape only carries the amount.
	entity = without(entity, "slug", "createdAt", "price")
	update = without(update, "price")
	if !reflect.DeepEqual(entity, update) {
		t.Fatalf("update fields differ from the entity:\n entity: %v\n update: %v", entity, update)
	}

	priceUpdate := propertyNames(t, ProductUpdateSchema(), "PriceUpdate")
	if !contains(priceUpdate, "amount") {
		t.Fatal("the price update must accept amount")
	}
	if contains(priceUpdate, "currency") {
		t.Fatal("the price update must not accept currency")
	}
}

// TestUpdateCategoryCarriesTheMutableFieldsOnly does the same for categories:
// everything the category has is mutable except the slug.
func TestUpdateCategoryCarriesTheMutableFieldsOnly(t *testing.T) {
	entity := propertyNames(t, CategorySchema(), "Category")
	update := propertyNames(t, CategoryUpdateSchema(), "UpdateCategory")

	if contains(update, "slug") {
		t.Fatal("the update body must not accept slug")
	}
	if !reflect.DeepEqual(without(entity, "slug"), update) {
		t.Fatalf("update fields differ from the entity:\n entity: %v\n update: %v", without(entity, "slug"), update)
	}
}

func propertyNames(t *testing.T, document []byte, definition string) []string {
	t.Helper()
	return sortedKeys(definitionProperties(t, document, definition))
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// without returns values minus the named ones, sorted, so two lists compare by
// membership instead of by construction order.
func without(values []string, drop ...string) []string {
	dropped := make(map[string]struct{}, len(drop))
	for _, name := range drop {
		dropped[name] = struct{}{}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := dropped[value]; !ok {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}
