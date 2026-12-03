package catalog

import "time"

// NewProduct is the body of POST /api/v1/products: the fields the client owns.
//
// CreatedAt is deliberately absent. The server stamps it from its clock, which
// is what makes the "new" filter meaningful for records created through the API;
// a client cannot backdate a product to dodge it. Everything else mirrors
// Product, and a test fails when the two field sets drift apart.
type NewProduct struct {
	Slug       string   `json:"slug" jsonschema:"required,pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Model      string   `json:"model" jsonschema:"required,pattern=\\S"`
	Category   string   `json:"category" jsonschema:"required,pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Price      Price    `json:"price" jsonschema:"required"`
	Specs      []string `json:"specs" jsonschema:"required,minItems=1"`
	Image      Image    `json:"image" jsonschema:"required"`
	Tags       *Tags    `json:"tags,omitempty"`
	OnOffer    bool     `json:"onOffer,omitempty"`
	OfferPrice *Price   `json:"offerPrice,omitempty"`
}

// Product builds the entity the store persists, stamping the creation date the
// client is not allowed to choose.
func (n NewProduct) Product(createdAt time.Time) Product {
	return Product{
		Slug:       n.Slug,
		Model:      n.Model,
		Category:   n.Category,
		Price:      n.Price,
		Specs:      n.Specs,
		Image:      n.Image,
		Tags:       n.Tags,
		CreatedAt:  createdAt,
		OnOffer:    n.OnOffer,
		OfferPrice: n.OfferPrice,
	}
}
