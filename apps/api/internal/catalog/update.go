package catalog

// PriceUpdate is the price the PATCH body may change: only the amount. The
// currency is fixed when the product is created, because the storefront shows
// one currency and changing it would reinterpret every stored amount; a body
// that carries it is rejected as an unknown field.
type PriceUpdate struct {
	Amount float64 `json:"amount" jsonschema:"required,minimum=0"`
}

// UpdateProduct is the body of PATCH /api/v1/products/{slug}: the fields the
// client may change, every one optional so an absent field keeps its stored
// value.
//
// The pointer is what tells "absent" from "zero": `onOffer: false` must clear a
// flag, and `model: ""` must be rejected by the schema, not confused with a
// field the client never sent. The slug is the resource key and lives in the
// path; createdAt and the image dimensions stay server-owned, so the body
// carries neither.
//
// The Clear* flags are not part of the wire document (json:"-"): they are how
// the transport reports an explicit JSON null, which a plain pointer cannot
// distinguish from an absent key.
type UpdateProduct struct {
	Model      *string      `json:"model,omitempty" jsonschema:"pattern=\\S"`
	Category   *string      `json:"category,omitempty" jsonschema:"pattern=^[a-z0-9]+(?:-[a-z0-9]+)*$"`
	Price      *PriceUpdate `json:"price,omitempty"`
	Specs      *[]string    `json:"specs,omitempty" jsonschema:"minItems=1"`
	Image      *NewImage    `json:"image,omitempty"`
	Tags       *Tags        `json:"tags,omitempty" jsonschema:"nullable"`
	OnOffer    *bool        `json:"onOffer,omitempty"`
	OfferPrice *Price       `json:"offerPrice,omitempty" jsonschema:"nullable"`

	ClearTags       bool `json:"-"`
	ClearOfferPrice bool `json:"-"`
}

// ApplyTo returns the product that results from applying the update to p. It is
// pure, so the store can decide when to apply it under its lock.
//
// The slug, the creation date and the price currency are never touched. A new
// image URL resets the dimensions because they described the previous file; the
// same URL keeps them and only rewrites the alt text.
func (u UpdateProduct) ApplyTo(p Product) Product {
	if u.Model != nil {
		p.Model = *u.Model
	}
	if u.Category != nil {
		p.Category = *u.Category
	}
	if u.Price != nil {
		p.Price.Amount = u.Price.Amount
	}
	if u.Specs != nil {
		p.Specs = *u.Specs
	}
	if u.Image != nil {
		if u.Image.URL != p.Image.URL {
			p.Image = Image{URL: u.Image.URL, Alt: u.Image.Alt}
		} else {
			p.Image.Alt = u.Image.Alt
		}
	}
	switch {
	case u.Tags != nil:
		p.Tags = u.Tags
	case u.ClearTags:
		p.Tags = nil
	}
	if u.OnOffer != nil {
		p.OnOffer = *u.OnOffer
	}
	switch {
	case u.OfferPrice != nil:
		p.OfferPrice = u.OfferPrice
	case u.ClearOfferPrice:
		p.OfferPrice = nil
	}
	return p
}

// UpdateCategory is the body of PATCH /api/v1/categories/{slug}. The slug is the
// resource key and lives in the path, so it is not here; everything else the
// category has is optional and keeps its stored value when absent.
//
// ClearImage is not part of the wire document (json:"-"): it is how the
// transport reports an explicit JSON null, which a plain pointer cannot
// distinguish from an absent key. An empty description clears the text.
type UpdateCategory struct {
	Label       *string   `json:"label,omitempty" jsonschema:"pattern=\\S"`
	Description *string   `json:"description,omitempty"`
	Image       *NewImage `json:"image,omitempty" jsonschema:"nullable"`

	ClearImage bool `json:"-"`
}

// ApplyTo returns the category that results from applying the update to c. The
// slug is never touched.
func (u UpdateCategory) ApplyTo(c Category) Category {
	if u.Label != nil {
		c.Label = *u.Label
	}
	if u.Description != nil {
		c.Description = *u.Description
	}
	switch {
	case u.Image != nil:
		c.Image = &Image{URL: u.Image.URL, Alt: u.Image.Alt}
	case u.ClearImage:
		c.Image = nil
	}
	return c
}
