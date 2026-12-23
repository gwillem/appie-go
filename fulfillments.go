package appie

import (
	"context"
	"fmt"
)

// FulfillmentStatus represents the delivery status of an order fulfillment.
type FulfillmentStatus string

const (
	// Granular delivery status constants returned by the AH API.
	FulfillmentSubmitted        FulfillmentStatus = "SUBMITTED"
	FulfillmentSubmittedWithETA FulfillmentStatus = "SUBMITTED_WITH_SHORTREC_ETA"
	FulfillmentReopened         FulfillmentStatus = "REOPENED"
	FulfillmentDelivered        FulfillmentStatus = "DELIVERED"
	FulfillmentCancelled        FulfillmentStatus = "CANCELLED"

	// FulfillmentOpen and FulfillmentClosed are the GraphQL filter values accepted
	// by the API. They map to groups of granular statuses:
	//   OPEN   → SUBMITTED, SUBMITTED_WITH_SHORTREC_ETA, REOPENED
	//   CLOSED → DELIVERED, CANCELLED
	// These are kept as the default filter values and for backwards compatibility.
	FulfillmentOpen   FulfillmentStatus = "OPEN"
	FulfillmentClosed FulfillmentStatus = "CLOSED"
)

// ErrOrderNotFound is returned by GetFulfillmentDetail for an order that is
// unknown or has not been submitted. It wraps ErrNotFound.
var ErrOrderNotFound = fmt.Errorf("order %w", ErrNotFound)

// FulfillmentOption configures a GetFulfillments call.
type FulfillmentOption func(*fulfillmentQuery)

type fulfillmentQuery struct {
	status FulfillmentStatus
	size   int
}

// WithStatus filters fulfillments by the given order status.
func WithStatus(s FulfillmentStatus) FulfillmentOption {
	return func(q *fulfillmentQuery) { q.status = s }
}

// WithSize limits the number of fulfillments requested (0 uses the API default).
// With a granular status such as FulfillmentDelivered, the limit applies before
// filtering, so fewer results may be returned.
func WithSize(n int) FulfillmentOption {
	return func(q *fulfillmentQuery) { q.size = n }
}

const fetchFulfillmentsQuery = `query FetchOrderFulfillments($status: FulfillmentStatus, $size: Int) {
  orderFulfillments(status: $status, size: $size) {
    result {
      __typename
      ...OrderFulfillment
    }
  }
}

fragment OrderFulfillment on Fulfillment {
  orderId
  shoppingType
  closingDateTime
  isAfterCutOff
  transactionCompleted
  modifiable
  delivery {
    deliveryMessage
    method
    slot {
      date
      dateDisplay
      timeDisplay
      startTime
      endTime
    }
    address {
      street
      houseNumber
      houseNumberExtra
      city
      postalCode
      countryCode
    }
    status
  }
  reopenable
  isSubscriptionOrder
  totalPrice {
    totalPrice {
      amount
    }
  }
}`

const fetchFulfillmentDetailQuery = `query FetchFullOrderFulfillment($orderId: Int!) {
  orderFulfillment(orderId: $orderId) {
    __typename
    ...FullOrderFulfillment
  }
}

fragment OrderProductFragment on Product {
  priceV2 {
    now {
      amount
    }
    was {
      amount
    }
  }
  brand
  listPrice {
    amount
  }
  hqId
  imagePack {
    medium {
      width
      height
      url
    }
  }
  category
  salesUnitSize
  title
  id
}

fragment OrderLineFragment on OrderLineV2 {
  quantity
  allocatedQuantity
  product {
    __typename
    ...OrderProductFragment
  }
}

fragment FullOrderFulfillment on Fulfillment {
  orderId
  closingDateTime
  cancellable
  totalPrice {
    beforeDiscount {
      amount
    }
    discount {
      amount
    }
    totalPrice {
      amount
    }
  }
  delivery {
    slot {
      date
      startTime
      endTime
    }
    homeShopCenterId
    status
    method
    address {
      postalCode
      city
      countryCode
      houseNumber
      houseNumberExtra
      street
    }
  }
  reopenable
  orderLines(sortType: TAXONOMY) {
    __typename
    ...OrderLineFragment
  }
}`

const fetchInvoiceIDQuery = `query FetchOrderInvoice($orderId: Int!) {
  orderFulfillment(orderId: $orderId) {
    costOverview {
      invoiceId
    }
  }
}`

type fulfillmentsGQLResponse struct {
	OrderFulfillments struct {
		Result []fulfillmentGQLResult `json:"result"`
	} `json:"orderFulfillments"`
}

type fulfillmentGQLResult struct {
	ShoppingType         string `json:"shoppingType"`
	ClosingDateTime      string `json:"closingDateTime"`
	IsAfterCutOff        bool   `json:"isAfterCutOff"`
	OrderID              int    `json:"orderId"`
	TransactionCompleted bool   `json:"transactionCompleted"`
	Modifiable           bool   `json:"modifiable"`
	Reopenable           bool   `json:"reopenable"`
	IsSubscriptionOrder  bool   `json:"isSubscriptionOrder"`
	TotalPrice           struct {
		TotalPrice struct {
			Amount float64 `json:"amount"`
		} `json:"totalPrice"`
	} `json:"totalPrice"`
	Delivery struct {
		FulfillmentDelivery
		DeliveryMessage string `json:"deliveryMessage"`
	} `json:"delivery"`
}

type fulfillmentDetailGQLResponse struct {
	OrderFulfillment struct {
		OrderID         int    `json:"orderId"`
		ClosingDateTime string `json:"closingDateTime"`
		Cancellable     bool   `json:"cancellable"`
		Reopenable      bool   `json:"reopenable"`
		TotalPrice      struct {
			BeforeDiscount struct {
				Amount float64 `json:"amount"`
			} `json:"beforeDiscount"`
			Discount struct {
				Amount float64 `json:"amount"`
			} `json:"discount"`
			TotalPrice struct {
				Amount float64 `json:"amount"`
			} `json:"totalPrice"`
		} `json:"totalPrice"`
		Delivery struct {
			Slot struct {
				Date      string `json:"date"`
				StartTime string `json:"startTime"`
				EndTime   string `json:"endTime"`
			} `json:"slot"`
			HomeShopCenterID int    `json:"homeShopCenterId"`
			Status           string `json:"status"`
			Method           string `json:"method"`
			Address          struct {
				PostalCode       string `json:"postalCode"`
				City             string `json:"city"`
				CountryCode      string `json:"countryCode"`
				HouseNumber      int    `json:"houseNumber"`
				HouseNumberExtra string `json:"houseNumberExtra"`
				Street           string `json:"street"`
			} `json:"address"`
		} `json:"delivery"`
		OrderLines []struct {
			Quantity          int `json:"quantity"`
			AllocatedQuantity int `json:"allocatedQuantity"`
			Product           *struct {
				ID      int    `json:"id"`
				Title   string `json:"title"`
				Brand   string `json:"brand"`
				HqID    int    `json:"hqId"`
				PriceV2 struct {
					Now *struct {
						Amount float64 `json:"amount"`
					} `json:"now"`
					Was *struct {
						Amount float64 `json:"amount"`
					} `json:"was"`
				} `json:"priceV2"`
				ListPrice *struct {
					Amount float64 `json:"amount"`
				} `json:"listPrice"`
				ImagePack []struct {
					Medium *struct {
						URL    string `json:"url"`
						Width  int    `json:"width"`
						Height int    `json:"height"`
					} `json:"medium"`
				} `json:"imagePack"`
				Category      string `json:"category"`
				SalesUnitSize string `json:"salesUnitSize"`
			} `json:"product"`
		} `json:"orderLines"`
	} `json:"orderFulfillment"`
}

// GetFulfillments retrieves order fulfillments via GraphQL. Without options it
// returns all open orders (SUBMITTED and SUBMITTED_WITH_SHORTREC_ETA).
// Use WithStatus to filter by a specific status and WithSize to limit results.
func (c *Client) GetFulfillments(ctx context.Context, opts ...FulfillmentOption) ([]Fulfillment, error) {
	q := fulfillmentQuery{status: FulfillmentOpen}
	for _, opt := range opts {
		opt(&q)
	}

	// Map granular delivery status constants to the OPEN/CLOSED filter the
	// GraphQL API accepts. The broad filter constants pass through unchanged.
	gqlStatus := string(q.status)
	switch q.status {
	case FulfillmentSubmitted, FulfillmentSubmittedWithETA, FulfillmentReopened:
		gqlStatus = "OPEN"
	case FulfillmentDelivered, FulfillmentCancelled:
		gqlStatus = "CLOSED"
	}

	vars := map[string]any{"status": gqlStatus}
	if q.size > 0 {
		vars["size"] = q.size
	}

	var resp fulfillmentsGQLResponse
	if err := c.DoGraphQL(ctx, fetchFulfillmentsQuery, vars, &resp); err != nil {
		return nil, fmt.Errorf("get fulfillments failed: %w", err)
	}

	results := resp.OrderFulfillments.Result
	fulfillments := make([]Fulfillment, 0, len(results))
	for _, r := range results {
		// The API only filters on OPEN/CLOSED, so apply a granular status here.
		if string(q.status) != gqlStatus && r.Delivery.Status != string(q.status) {
			continue
		}
		fulfillments = append(fulfillments, Fulfillment{
			OrderID:              r.OrderID,
			Status:               r.Delivery.Status,
			ShoppingType:         r.ShoppingType,
			TotalPrice:           r.TotalPrice.TotalPrice.Amount,
			TransactionCompleted: r.TransactionCompleted,
			Modifiable:           r.Modifiable,
			Reopenable:           r.Reopenable,
			IsSubscriptionOrder:  r.IsSubscriptionOrder,
			DeliveryMessage:      r.Delivery.DeliveryMessage,
			ClosingDateTime:      r.ClosingDateTime,
			IsAfterCutOff:        r.IsAfterCutOff,
			Delivery:             r.Delivery.FulfillmentDelivery,
		})
	}
	return fulfillments, nil
}

// GetFulfillmentDetail retrieves the full details of a specific order,
// including all order lines with product information.
func (c *Client) GetFulfillmentDetail(ctx context.Context, orderID int) (*FulfillmentDetail, error) {
	vars := map[string]any{
		"orderId": orderID,
	}

	var resp fulfillmentDetailGQLResponse
	if err := c.DoGraphQL(ctx, fetchFulfillmentDetailQuery, vars, &resp); err != nil {
		return nil, fmt.Errorf("get fulfillment detail failed: %w", err)
	}

	r := resp.OrderFulfillment
	if r.OrderID == 0 { // the API returns null for an unknown order
		return nil, fmt.Errorf("order %d: %w", orderID, ErrOrderNotFound)
	}
	detail := &FulfillmentDetail{
		OrderID:             r.OrderID,
		ClosingDateTime:     r.ClosingDateTime,
		Cancellable:         r.Cancellable,
		Reopenable:          r.Reopenable,
		TotalPrice:          r.TotalPrice.TotalPrice.Amount,
		PriceBeforeDiscount: r.TotalPrice.BeforeDiscount.Amount,
		Discount:            r.TotalPrice.Discount.Amount,
		OrderLines:          make([]OrderLine, 0, len(r.OrderLines)),
		Delivery: FulfillmentDelivery{
			Status: r.Delivery.Status,
			Method: r.Delivery.Method,
			Slot: DeliverySlot{
				Date:      r.Delivery.Slot.Date,
				StartTime: r.Delivery.Slot.StartTime,
				EndTime:   r.Delivery.Slot.EndTime,
			},
			Address: Address{
				Street:           r.Delivery.Address.Street,
				HouseNumber:      r.Delivery.Address.HouseNumber,
				HouseNumberExtra: r.Delivery.Address.HouseNumberExtra,
				PostalCode:       r.Delivery.Address.PostalCode,
				City:             r.Delivery.Address.City,
				CountryCode:      r.Delivery.Address.CountryCode,
			},
		},
	}
	// Requested separately, because the API fails the whole query for orders
	// without costs, such as cancelled ones.
	if r.Delivery.Status == string(FulfillmentDelivered) {
		invoiceID, err := c.getInvoiceID(ctx, orderID)
		if err != nil {
			c.logger.Printf("%v (continuing without invoice id)", err)
		}
		detail.InvoiceID = invoiceID
	}

	for _, ol := range r.OrderLines {
		line := OrderLine{
			Quantity:          ol.Quantity,
			AllocatedQuantity: ol.AllocatedQuantity,
		}
		if ol.Product != nil {
			p := &OrderLineProduct{
				ID:            ol.Product.ID,
				Title:         ol.Product.Title,
				Brand:         ol.Product.Brand,
				SalesUnitSize: ol.Product.SalesUnitSize,
				Category:      ol.Product.Category,
			}
			if ol.Product.PriceV2.Now != nil {
				p.CurrentPrice = ol.Product.PriceV2.Now.Amount
			}
			if ol.Product.PriceV2.Was != nil {
				p.WasPrice = ol.Product.PriceV2.Was.Amount
			}
			if ol.Product.ListPrice != nil {
				p.ListPrice = ol.Product.ListPrice.Amount
			}
			if len(ol.Product.ImagePack) > 0 && ol.Product.ImagePack[0].Medium != nil {
				p.ImageURL = ol.Product.ImagePack[0].Medium.URL
			}
			line.Product = p
		}
		detail.OrderLines = append(detail.OrderLines, line)
	}

	return detail, nil
}

func (c *Client) getInvoiceID(ctx context.Context, orderID int) (string, error) {
	var resp struct {
		OrderFulfillment struct {
			// Can be null, also for delivered orders.
			CostOverview *struct {
				InvoiceID string `json:"invoiceId"`
			} `json:"costOverview"`
		} `json:"orderFulfillment"`
	}
	if err := c.DoGraphQL(ctx, fetchInvoiceIDQuery, map[string]any{"orderId": orderID}, &resp); err != nil {
		return "", fmt.Errorf("get order invoice failed: %w", err)
	}
	if resp.OrderFulfillment.CostOverview == nil {
		return "", nil
	}
	return resp.OrderFulfillment.CostOverview.InvoiceID, nil
}

// GetOrderHistory is a convenience wrapper for GetFulfillments with status CLOSED.
// size controls how many orders to return; 0 uses a large default (200).
func (c *Client) GetOrderHistory(ctx context.Context, size int) ([]Fulfillment, error) {
	if size <= 0 {
		size = 200
	}
	return c.GetFulfillments(ctx, WithStatus(FulfillmentClosed), WithSize(size))
}

// GetOrderHistoryDetail is a convenience wrapper for GetFulfillmentDetail.
func (c *Client) GetOrderHistoryDetail(ctx context.Context, orderID int) (*FulfillmentDetail, error) {
	return c.GetFulfillmentDetail(ctx, orderID)
}
