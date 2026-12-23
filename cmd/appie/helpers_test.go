package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appie "github.com/gwillem/appie-go"
)

func TestFindList(t *testing.T) {
	lists := []appie.ShoppingList{
		{ID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Name: "Boodschappen"},
		{ID: "11111111-2222-3333-4444-555555555555", Name: "Weekmenu"},
	}

	t.Run("exact match", func(t *testing.T) {
		got, err := findList(lists, "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Name != "Boodschappen" {
			t.Fatalf("got %q, want %q", got.Name, "Boodschappen")
		}
	})

	t.Run("not found", func(t *testing.T) {
		_, err := findList(lists, "00000000-0000-0000-0000-000000000000")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("prefix does not match", func(t *testing.T) {
		_, err := findList(lists, "aaaaaaaa")
		if err == nil {
			t.Fatal("expected error for prefix match, got nil")
		}
	})
}

func TestHasFulfillmentDetail(t *testing.T) {
	if !hasFulfillmentDetail(nil) {
		t.Error("order that is not open: want fulfillment detail")
	}
	for status, want := range map[string]bool{
		"SUBMITTED":                   false,
		"REOPENED":                    false,
		"CONFIRMED":                   false,
		"SUBMITTED_WITH_SHORTREC_ETA": true,
	} {
		if got := hasFulfillmentDetail(&appie.Fulfillment{Status: status}); got != want {
			t.Errorf("%s: got %v, want %v", status, got, want)
		}
	}
}

func TestPrintFulfillmentDetail(t *testing.T) {
	product := &appie.OrderLineProduct{ID: 1, Title: "Melk", CurrentPrice: 3}
	render := func(d *appie.FulfillmentDetail) string {
		t.Helper()
		var buf bytes.Buffer
		if err := printFulfillmentDetail(&buf, d); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(buf.String()), " ")
	}

	delivered := &appie.FulfillmentDetail{OrderID: 7, ClosingDateTime: "2025-04-14T22:59:00Z", PriceBeforeDiscount: 12, Discount: 7, TotalPrice: 6}
	delivered.Delivery.Status = "DELIVERED"
	delivered.OrderLines = []appie.OrderLine{
		{Quantity: 4, AllocatedQuantity: 3, Product: product},
		{Quantity: 2, AllocatedQuantity: 2},
	}
	got := render(delivered)
	for _, want := range []string{"Order 7 DELIVERED", "3/4 9.00", "(product no longer available) 2", "12.00 before discount", "- 7.00 bonus", "1.00 other costs", "2 items 6.00"} {
		if !strings.Contains(got, want) {
			t.Errorf("delivered: missing %q in %q", want, got)
		}
	}

	delivered.PriceBeforeDiscount, delivered.Discount, delivered.TotalPrice = 9, 0, 14
	got = render(delivered)
	for _, want := range []string{"9.00 before discount", "5.00 other costs", "2 items 14.00", "current prices"} {
		if !strings.Contains(got, want) {
			t.Errorf("costs without discount: missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "bonus") {
		t.Errorf("costs without discount: unexpected bonus line in %q", got)
	}

	cancelled := &appie.FulfillmentDetail{OrderID: 9, OrderLines: []appie.OrderLine{{Quantity: 2, Product: product}}}
	cancelled.Delivery.Status = "CANCELLED"
	if got := render(cancelled); !strings.Contains(got, "1 items 0.00") {
		t.Errorf("cancelled: got %q, want a total of 0.00", got)
	}

	open := &appie.FulfillmentDetail{OrderID: 8, ClosingDateTime: "2025-04-14T22:59:00Z"}
	open.Delivery.Status = "SUBMITTED_WITH_SHORTREC_ETA"
	open.OrderLines = []appie.OrderLine{{Quantity: 2, Product: product}}
	got = render(open)
	if strings.Contains(got, "closed") || !strings.Contains(got, "Melk 2 6.00") || !strings.Contains(got, "1 items 6.00") {
		t.Errorf("open: got %q", got)
	}
}

func TestEnsureOrderOpen(t *testing.T) {
	for _, tc := range []struct {
		status      string
		afterCutOff bool
		wantReopen  bool
		wantErr     string
	}{
		{"SUBMITTED", false, true, ""},
		{"CONFIRMED", false, true, ""},
		{"SUBMITTED_WITH_SHORTREC_ETA", false, true, ""},
		{"REOPENED", false, false, ""},
		{"SUBMITTED", true, false, "can no longer be changed"},
		{"REOPENED", true, false, "can no longer be changed"},
	} {
		t.Run(fmt.Sprintf("%s after cut-off=%v", tc.status, tc.afterCutOff), func(t *testing.T) {
			reopened := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				reopened = true
				if _, err := w.Write([]byte(`{"data": {"orderReopen": {"status": "SUCCESS"}}}`)); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()

			// AH reports modifiable for every order, also after the cut-off.
			orders := []appie.Fulfillment{{OrderID: 7, Status: tc.status, Modifiable: true, IsAfterCutOff: tc.afterCutOff}}
			var stderr bytes.Buffer
			err := ensureOrderOpen(t.Context(), &stderr, appie.New(appie.WithBaseURL(srv.URL)), orders, 7)

			if reopened != tc.wantReopen {
				t.Errorf("reopened=%v, want %v", reopened, tc.wantReopen)
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stderr.String(), "Submit it again in the AH app") {
				t.Errorf("got %q, want a warning to submit the order", stderr.String())
			}
		})
	}
}
