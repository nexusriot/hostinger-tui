package hostinger

import (
	"context"
	"fmt"
	"net/http"
)

// ListCatalog — GET /billing/v1/catalog. Returns purchasable items + prices.
func (c *Client) ListCatalog(ctx context.Context) ([]CatalogItem, error) {
	items, err := c.listPaged(ctx, "/api/billing/v1/catalog")
	if err != nil {
		return nil, err
	}
	out := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		ci := CatalogItem{
			ID:       mapStr(it, "id"),
			Name:     mapStr(it, "name"),
			Category: mapStr(it, "category"),
			Raw:      it,
		}
		if prices, ok := it["prices"].([]any); ok {
			for _, p := range prices {
				if pm, ok := p.(map[string]any); ok {
					ci.Prices = append(ci.Prices, CatalogPrice{
						ID:         mapStr(pm, "id"),
						Name:       mapStr(pm, "name"),
						Currency:   mapStr(pm, "currency", "currency_code"),
						Price:      mapInt(pm, "price"),
						FirstPrice: mapInt(pm, "first_period_price", "first_price"),
						Period:     mapInt(pm, "period"),
						PeriodUnit: mapStr(pm, "period_unit"),
						Raw:        pm,
					})
				}
			}
		}
		out = append(out, ci)
	}
	return out, nil
}

// SetDefaultPaymentMethod — POST /payment-methods/{id}.
func (c *Client) SetDefaultPaymentMethod(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/billing/v1/payment-methods/%d", id), nil, nil)
}

// DeletePaymentMethod — DELETE /payment-methods/{id}.
func (c *Client) DeletePaymentMethod(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/billing/v1/payment-methods/%d", id), nil, nil)
}
