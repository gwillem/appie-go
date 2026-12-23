package appie

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestGetFulfillments(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		var req graphQLRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}

		status, ok := req.Variables["status"].(string)
		if !ok {
			t.Fatal("expected status variable")
		}

		resp := graphQLResponse[json.RawMessage]{
			Data: json.RawMessage(`{
				"orderFulfillments": {
					"result": [
						{
							"orderId": 387946303,
							"transactionCompleted": true,
							"modifiable": false,
							"reopenable": false,
							"isSubscriptionOrder": false,
							"totalPrice": {
								"totalPrice": {"amount": 78.54}
							},
							"delivery": {
								"deliveryMessage": "Bezorgd op dinsdag 15 april",
								"method": "HOME",
								"homeShopCenterId": 1234,
								"status": "DELIVERED",
								"slot": {"date": "2025-04-15", "startTime": "18:00", "endTime": "20:00"}
							}
						},
						{
							"orderId": 387000100,
							"transactionCompleted": true,
							"modifiable": false,
							"reopenable": true,
							"isSubscriptionOrder": true,
							"totalPrice": {
								"totalPrice": {"amount": 45.20}
							},
							"delivery": {
								"deliveryMessage": "Bezorgd op maandag 7 april",
								"method": "PICKUP",
								"homeShopCenterId": 5678,
								"status": "DELIVERED",
								"slot": {"date": "2025-04-07", "startTime": "", "endTime": ""}
							}
						}
					]
				}
			}`),
		}
		_ = status
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("test", "test"))

	t.Run("closed", func(t *testing.T) {
		fulfillments, err := client.GetFulfillments(context.Background(), WithStatus(FulfillmentClosed), WithSize(25))
		if err != nil {
			t.Fatal(err)
		}
		if len(fulfillments) != 2 {
			t.Fatalf("got %d fulfillments, want 2", len(fulfillments))
		}

		f := fulfillments[0]
		if f.OrderID != 387946303 {
			t.Errorf("got OrderID %d, want 387946303", f.OrderID)
		}
		if f.TotalPrice != 78.54 {
			t.Errorf("got TotalPrice %.2f, want 78.54", f.TotalPrice)
		}
		if f.Delivery.Slot.Date != "2025-04-15" {
			t.Errorf("got Date %q, want 2025-04-15", f.Delivery.Slot.Date)
		}
		if f.Delivery.Method != "HOME" {
			t.Errorf("got Method %q, want HOME", f.Delivery.Method)
		}
		if f.Delivery.Slot.StartTime != "18:00" {
			t.Errorf("got StartTime %q, want 18:00", f.Delivery.Slot.StartTime)
		}
		if f.DeliveryMessage != "Bezorgd op dinsdag 15 april" {
			t.Errorf("got DeliveryMessage %q", f.DeliveryMessage)
		}
		if !f.TransactionCompleted {
			t.Error("expected TransactionCompleted=true")
		}
		if f.Modifiable {
			t.Error("expected Modifiable=false")
		}

		f2 := fulfillments[1]
		if !f2.IsSubscriptionOrder {
			t.Error("expected IsSubscriptionOrder=true")
		}
		if !f2.Reopenable {
			t.Error("expected Reopenable=true")
		}
	})

	t.Run("open_default", func(t *testing.T) {
		fulfillments, err := client.GetFulfillments(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(fulfillments) != 2 {
			t.Fatalf("got %d fulfillments, want 2", len(fulfillments))
		}
	})
}

func TestGetFulfillmentsStatusMapping(t *testing.T) {
	cases := []struct {
		status        FulfillmentStatus
		wantGQLStatus string
	}{
		{FulfillmentSubmitted, "OPEN"},
		{FulfillmentSubmittedWithETA, "OPEN"},
		{FulfillmentReopened, "OPEN"},
		{FulfillmentOpen, "OPEN"},
		{FulfillmentDelivered, "CLOSED"},
		{FulfillmentCancelled, "CLOSED"},
		{FulfillmentClosed, "CLOSED"},
	}

	for _, tc := range cases {
		t.Run(string(tc.status), func(t *testing.T) {
			var gotStatus string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req graphQLRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				gotStatus, _ = req.Variables["status"].(string)
				resp := graphQLResponse[json.RawMessage]{
					Data: json.RawMessage(`{"orderFulfillments":{"result":[]}}`),
				}
				json.NewEncoder(w).Encode(resp)
			}))
			defer srv.Close()

			client := New(WithBaseURL(srv.URL), WithTokens("test", "test"))
			_, err := client.GetFulfillments(context.Background(), WithStatus(tc.status))
			if err != nil {
				t.Fatal(err)
			}
			if gotStatus != tc.wantGQLStatus {
				t.Errorf("status %q: sent GraphQL status %q, want %q", tc.status, gotStatus, tc.wantGQLStatus)
			}
		})
	}
}

func TestGetFulfillmentDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		var req graphQLRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}

		orderID, ok := req.Variables["orderId"].(float64)
		if !ok || int(orderID) != 387946303 {
			t.Errorf("expected orderId 387946303, got %v", req.Variables["orderId"])
		}

		resp := graphQLResponse[json.RawMessage]{
			Data: json.RawMessage(`{
				"orderFulfillment": {
					"orderId": 387946303,
					"closingDateTime": "2025-04-14T22:59:00Z",
					"cancellable": false,
					"reopenable": false,
					"delivery": {
						"slot": {
							"date": "2025-04-15",
							"startTime": "18:00",
							"endTime": "20:00"
						},
						"homeShopCenterId": 1234,
						"status": "DELIVERED",
						"method": "HOME",
						"address": {
							"postalCode": "1234AB",
							"city": "Amsterdam",
							"countryCode": "NL",
							"houseNumber": 42,
							"houseNumberExtra": "B",
							"street": "Keizersgracht"
						}
					},
					"costOverview": {
						"invoiceId": "3879463-00123"
					},
					"orderLines": [
						{
							"quantity": 2,
							"allocatedQuantity": 2,
							"product": {
								"id": 164358,
								"title": "AH Oranje zoete aardappel",
								"brand": "AH",
								"hqId": 164358,
								"priceV2": {
									"now": {"amount": 3.79},
									"was": null
								},
								"listPrice": {"amount": 3.79},
								"imagePack": [
									{
										"medium": {
											"url": "https://static.ah.nl/dam/product/164358_medium.jpg",
											"width": 200,
											"height": 200
										}
									}
								],
								"category": "Groente, aardappelen",
								"salesUnitSize": "1 kg"
							}
						},
						{
							"quantity": 1,
							"allocatedQuantity": 1,
							"product": {
								"id": 371880,
								"title": "Optimel Drinkyoghurt aardbei",
								"brand": "Optimel",
								"hqId": 371880,
								"priceV2": {
									"now": {"amount": 1.19},
									"was": {"amount": 1.59}
								},
								"listPrice": {"amount": 1.59},
								"imagePack": null,
								"category": "Zuivel, eieren",
								"salesUnitSize": "1 L"
							}
						},
						{
							"quantity": 3,
							"allocatedQuantity": 2,
							"product": null
						}
					]
				}
			}`),
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL), WithTokens("test", "test"))
	detail, err := client.GetFulfillmentDetail(context.Background(), 387946303)
	if err != nil {
		t.Fatal(err)
	}

	if detail.OrderID != 387946303 {
		t.Errorf("got OrderID %d, want 387946303", detail.OrderID)
	}
	if detail.ClosingDateTime != "2025-04-14T22:59:00Z" {
		t.Errorf("got ClosingDateTime %q", detail.ClosingDateTime)
	}
	if detail.InvoiceID != "3879463-00123" {
		t.Errorf("got InvoiceID %q, want 3879463-00123", detail.InvoiceID)
	}
	if detail.Delivery.Slot.StartTime != "18:00" {
		t.Errorf("got StartTime %q, want 18:00", detail.Delivery.Slot.StartTime)
	}
	if detail.Delivery.Address.City != "Amsterdam" {
		t.Errorf("got City %q, want Amsterdam", detail.Delivery.Address.City)
	}
	if detail.Delivery.Address.HouseNumberExtra != "B" {
		t.Errorf("got HouseNumberExtra %q, want B", detail.Delivery.Address.HouseNumberExtra)
	}

	if len(detail.OrderLines) != 3 {
		t.Fatalf("got %d order lines, want 3", len(detail.OrderLines))
	}

	ol := detail.OrderLines[0]
	if ol.Quantity != 2 {
		t.Errorf("line 0: got Quantity %d, want 2", ol.Quantity)
	}
	if ol.Product == nil {
		t.Fatal("line 0: expected product")
	}
	if ol.Product.ID != 164358 {
		t.Errorf("line 0: got product ID %d, want 164358", ol.Product.ID)
	}
	if ol.Product.Title != "AH Oranje zoete aardappel" {
		t.Errorf("line 0: got Title %q", ol.Product.Title)
	}
	if ol.Product.CurrentPrice != 3.79 {
		t.Errorf("line 0: got CurrentPrice %.2f, want 3.79", ol.Product.CurrentPrice)
	}
	if ol.Product.ImageURL != "https://static.ah.nl/dam/product/164358_medium.jpg" {
		t.Errorf("line 0: got ImageURL %q", ol.Product.ImageURL)
	}

	// Discounted product
	ol2 := detail.OrderLines[1]
	if ol2.Product.CurrentPrice != 1.19 {
		t.Errorf("line 1: got CurrentPrice %.2f, want 1.19", ol2.Product.CurrentPrice)
	}
	if ol2.Product.WasPrice != 1.59 {
		t.Errorf("line 1: got WasPrice %.2f, want 1.59", ol2.Product.WasPrice)
	}

	// Nil product (unavailable)
	ol3 := detail.OrderLines[2]
	if ol3.Product != nil {
		t.Error("line 2: expected nil product")
	}
	if ol3.Quantity != 3 {
		t.Errorf("line 2: got Quantity %d, want 3", ol3.Quantity)
	}
	if ol3.AllocatedQuantity != 2 {
		t.Errorf("line 2: got AllocatedQuantity %d, want 2", ol3.AllocatedQuantity)
	}
}

func TestGetFulfillmentsFiltersAndKeepsDeliveryFields(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req graphQLRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		query = req.Query
		if err := json.NewEncoder(w).Encode(graphQLResponse[json.RawMessage]{Data: json.RawMessage(`{
			"orderFulfillments": {"result": [
				{"orderId": 1, "shoppingType": "DELIVERY", "closingDateTime": "2025-04-14T22:59:00Z", "isAfterCutOff": true, "delivery": {
					"status": "DELIVERED", "method": "HOME_DELIVERY", "deliveryMessage": "Bezorgd",
					"slot": {"date": "2025-04-15", "dateDisplay": "dinsdag 15 april", "timeDisplay": "18:00 - 20:00"},
					"address": {"street": "Keizersgracht", "houseNumber": 42, "city": "Amsterdam"}}},
				{"orderId": 2, "delivery": {"status": "CANCELLED"}}
			]}
		}`)}); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	client := New(WithBaseURL(srv.URL))

	for status, want := range map[FulfillmentStatus][]int{
		FulfillmentDelivered: {1},
		FulfillmentCancelled: {2},
		FulfillmentClosed:    {1, 2},
	} {
		got, err := client.GetFulfillments(context.Background(), WithStatus(status))
		if err != nil {
			t.Fatal(err)
		}
		var ids []int
		for _, f := range got {
			ids = append(ids, f.OrderID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("%s: got orders %v, want %v", status, ids, want)
		}
	}

	got, err := client.GetFulfillments(context.Background(), WithStatus(FulfillmentClosed))
	if err != nil {
		t.Fatal(err)
	}
	f := got[0]
	if !f.IsAfterCutOff || f.ClosingDateTime != "2025-04-14T22:59:00Z" {
		t.Errorf("got IsAfterCutOff %v, ClosingDateTime %q", f.IsAfterCutOff, f.ClosingDateTime)
	}
	if f.ShoppingType != "DELIVERY" || f.DeliveryMessage != "Bezorgd" {
		t.Errorf("got ShoppingType %q, DeliveryMessage %q", f.ShoppingType, f.DeliveryMessage)
	}
	if f.Delivery.Slot.DateDisplay != "dinsdag 15 april" || f.Delivery.Slot.TimeDisplay != "18:00 - 20:00" {
		t.Errorf("display slot not populated: %+v", f.Delivery.Slot)
	}
	if f.Delivery.Address.City != "Amsterdam" || f.Delivery.Address.HouseNumber != 42 {
		t.Errorf("address not populated: %+v", f.Delivery.Address)
	}
	for _, field := range []string{"shoppingType", "closingDateTime", "isAfterCutOff", "dateDisplay", "timeDisplay", "address"} {
		if !strings.Contains(query, field) {
			t.Errorf("query does not request %s", field)
		}
	}
}

func TestGetFulfillmentDetailNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(`{"data": {"orderFulfillment": null}}`)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL))
	if _, err := client.GetFulfillmentDetail(context.Background(), 1); !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("got error %v, want ErrOrderNotFound", err)
	}
}

func TestGetFulfillmentDetailInvoiceErrors(t *testing.T) {
	for _, tc := range []struct {
		status, wantInvoice string
		invoiceFails        bool
	}{
		{"DELIVERED", "INV-1", false},
		{"DELIVERED", "", true},
		{"CANCELLED", "", true},
	} {
		t.Run(fmt.Sprintf("%s fails=%v", tc.status, tc.invoiceFails), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req graphQLRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				body := `{"data": {"orderFulfillment": {"orderId": 1, "delivery": {"status": "` + tc.status + `"}}}}`
				if strings.Contains(req.Query, "costOverview") {
					body = `{"data": {"orderFulfillment": {"costOverview": {"invoiceId": "INV-1"}}}}`
					if tc.invoiceFails { // as the API does for cancelled orders
						body = `{"errors": [{"message": "Subgraph errors redacted"}]}`
					}
				}
				if _, err := w.Write([]byte(body)); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()

			detail, err := New(WithBaseURL(srv.URL)).GetFulfillmentDetail(t.Context(), 1)
			if err != nil {
				t.Fatal(err)
			}
			if detail.InvoiceID != tc.wantInvoice {
				t.Errorf("got invoice %q, want %q", detail.InvoiceID, tc.wantInvoice)
			}
			if detail.OrderLines == nil {
				t.Error("OrderLines is nil, want an empty slice")
			}
		})
	}
}
