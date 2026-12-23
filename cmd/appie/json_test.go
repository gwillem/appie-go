package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	appie "github.com/gwillem/appie-go"
)

func TestPrintJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := printJSON(&buf, []appie.Bargain(nil)); err != nil || buf.String() != "[]\n" {
		t.Errorf("nil slice: got %q, %v, want []", buf.String(), err)
	}
	buf.Reset()
	list := appie.ShoppingList{ID: "a", Name: "Hak & Co", Items: []appie.ListItem{}}
	if err := printJSON(&buf, list); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"items": []`, `"itemCount": 0`, `"Hak & Co"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("empty list: missing %s in %s", want, buf.String())
		}
	}
}

// AH serves changeable orders in another format, but the JSON must have one shape.
func TestOrderToDetail(t *testing.T) {
	order := &appie.Order{ID: "7", State: "SUBMITTED", Items: []appie.OrderItem{
		{ProductID: 1, Quantity: 2, Product: &appie.Product{ID: 1, Title: "Melk", UnitSize: "1 L", Price: appie.Price{Now: 2, Was: 3}}},
		{ProductID: 5, Quantity: 1},
	}}
	f := &appie.Fulfillment{OrderID: 7, Status: "SUBMITTED", TotalPrice: 4, ClosingDateTime: "2026-12-28T22:59:00Z", Reopenable: true}
	f.Delivery.Slot.Date = "2026-12-29"

	d := orderToDetail(order, f, 7)
	if d.OrderID != 7 || d.Delivery.Status != "SUBMITTED" || d.Delivery.Slot.Date != "2026-12-29" || d.ClosingDateTime != f.ClosingDateTime || !d.Reopenable {
		t.Errorf("order fields: %+v", d)
	}
	if d.PriceBeforeDiscount != 6 || d.Discount == nil || *d.Discount != 2 || d.TotalPrice == nil || *d.TotalPrice != 4 {
		t.Errorf("prices: %+v", d)
	}
	if len(d.OrderLines) != 2 {
		t.Fatalf("lines: %+v", d.OrderLines)
	}
	p := d.OrderLines[0].Product
	if d.OrderLines[0].Quantity != 2 || p.ID != 1 || p.Title != "Melk" || p.SalesUnitSize != "1 L" || p.CurrentPrice != 2 || p.WasPrice != 3 {
		t.Errorf("line: %+v %+v", d.OrderLines[0], p)
	}
	if p := d.OrderLines[1].Product; p == nil || p.ID != 5 {
		t.Errorf("line without product details: %+v, want ID 5", p)
	}

	// The active cart has no fulfillment.
	d = orderToDetail(&appie.Order{ID: "8", State: "NEW"}, nil, 8)
	if d.OrderID != 8 || d.Delivery.Status != "NEW" {
		t.Errorf("cart: %+v", d)
	}
	if b, _ := json.Marshal(d); !strings.Contains(string(b), `"orderLines":[]`) {
		t.Errorf("empty cart: got %s", b)
	}

	// Without order summary the totals are unknown, and AH never tells whether a
	// changeable order can be cancelled.
	b, err := json.Marshal(orderToDetail(order, nil, 7))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"cancellable", "discount", "totalPrice"} {
		if strings.Contains(string(b), `"`+field+`"`) {
			t.Errorf("unknown %s is in the JSON: %s", field, b)
		}
	}
	if !strings.Contains(string(b), `"priceBeforeDiscount":6`) {
		t.Errorf("missing priceBeforeDiscount: %s", b)
	}
}

func TestSortByPrice(t *testing.T) {
	products := []appie.Product{{ID: 1, Price: appie.Price{Now: 3}}, {ID: 2, Price: appie.Price{Now: 1}}}
	sortByPrice(products)
	if products[0].ID != 2 {
		t.Errorf("got %+v, want the cheapest first", products)
	}
}
