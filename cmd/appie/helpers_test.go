package main

import (
	"bytes"
	"context"
	"errors"
	"io"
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

func TestChangeOrder(t *testing.T) {
	const submit = "Submit it again in the AH app"
	for _, tc := range []struct {
		name, status string
		afterCutOff  bool
		changeFails  bool
		revertFails  bool
		wantCalls    string // API calls and the change itself, in order
		wantErr      string
		wantStderr   string
	}{
		{name: "submitted", status: "SUBMITTED", wantCalls: "reopen change", wantStderr: submit},
		{name: "with ETA", status: "SUBMITTED_WITH_SHORTREC_ETA", wantCalls: "reopen change", wantStderr: submit},
		{name: "already reopened", status: "REOPENED", wantCalls: "change", wantStderr: submit},
		{name: "after cut-off", status: "SUBMITTED", afterCutOff: true, wantErr: "can no longer be changed"},
		{name: "reopened after cut-off", status: "REOPENED", afterCutOff: true, wantErr: "can no longer be changed"},
		{name: "change fails", status: "SUBMITTED", changeFails: true, wantCalls: "reopen change revert", wantErr: "rejected", wantStderr: "back to its submitted state"},
		{name: "change and revert fail", status: "SUBMITTED", changeFails: true, revertFails: true, wantCalls: "reopen change revert", wantErr: "rejected", wantStderr: submit},
		{name: "change fails on reopened order", status: "REOPENED", changeFails: true, wantCalls: "change", wantErr: "rejected", wantStderr: submit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				call, resp := "reopen", `{"data": {"orderReopen": {"status": "SUCCESS"}}}`
				if strings.Contains(string(body), "orderRevert") {
					call, resp = "revert", `{"data": {"orderRevert": {"status": "SUCCESS"}}}`
					if tc.revertFails {
						resp = `{"data": {"orderRevert": {"status": "FAILED"}}}`
					}
				}
				calls = append(calls, call)
				if _, err := w.Write([]byte(resp)); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()

			// AH reports modifiable for every order, also after the cut-off.
			orders := []appie.Fulfillment{{OrderID: 7, Status: tc.status, Modifiable: true, IsAfterCutOff: tc.afterCutOff}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var stderr bytes.Buffer
			err := changeOrder(ctx, &stderr, appie.New(appie.WithBaseURL(srv.URL)), orders, 7, func() error {
				calls = append(calls, "change")
				if tc.changeFails {
					cancel() // the revert must also work after Ctrl-C
					return errors.New("rejected")
				}
				return nil
			})

			if got := strings.Join(calls, " "); got != tc.wantCalls {
				t.Errorf("got calls %q, want %q", got, tc.wantCalls)
			}
			if (err == nil) != (tc.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("got error %v, want %q", err, tc.wantErr)
			}
			if !strings.Contains(stderr.String(), tc.wantStderr) || (tc.wantStderr == "" && stderr.Len() > 0) {
				t.Errorf("got stderr %q, want %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestOrderUnknownArgument(t *testing.T) {
	for arg, want := range map[string]string{
		"123": `unknown argument "123", did you mean: appie order show 123`,
		"rm":  `unknown command "rm", see: appie order --help`,
	} {
		if err := (&orderCommand{}).Execute([]string{arg, "9"}); err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", arg, err, want)
		}
	}
}
