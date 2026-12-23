package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strconv"
	"text/tabwriter"
	"time"

	appie "github.com/gwillem/appie-go"
)

type orderCommand struct {
	List   orderListCommand   `command:"list" description:"List orders (open by default)"`
	Show   orderShowCommand   `command:"show" description:"Show contents of an order"`
	Add    orderAddCommand    `command:"add" description:"Add a product to an order"`
	Remove orderRemoveCommand `command:"remove" description:"Remove a product from an order"`
}

func printFulfillmentList(fulfillments []appie.Fulfillment) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(w, "\t%s\t%s\t%s\t%s\t\n", "Order", "Status", "Delivery", "Total")
	for _, f := range fulfillments {
		delivery := formatNLDate(f.Delivery.Slot.Date)
		if f.Delivery.Slot.StartTime != "" {
			delivery += fmt.Sprintf("  %s-%s", f.Delivery.Slot.StartTime, f.Delivery.Slot.EndTime)
		}
		fmt.Fprintf(w, "\t%d\t%s\t%s\t%.2f\t\n", f.OrderID, f.Status, delivery, f.TotalPrice)
	}
	return w.Flush()
}

// formatNLDate formats an ISO date (2006-01-02) as Dutch long form: "dinsdag 15 april 2025".
func formatNLDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	days := [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}
	months := [...]string{
		"", "januari", "februari", "maart", "april", "mei", "juni",
		"juli", "augustus", "september", "oktober", "november", "december",
	}
	return fmt.Sprintf("%s %d %s %d", days[t.Weekday()], t.Day(), months[t.Month()], t.Year())
}

func findFulfillment(fulfillments []appie.Fulfillment, orderID string) *appie.Fulfillment {
	for i, f := range fulfillments {
		if strconv.Itoa(f.OrderID) == orderID {
			return &fulfillments[i]
		}
	}
	return nil
}

// changeOrder runs change on an open order before its cut-off, and reopens the order
// first if needed. appie cannot submit an order, so it tells the user on stderr to
// do that. If change fails, an order that was reopened here is reverted.
func changeOrder(ctx context.Context, stderr io.Writer, client *appie.Client, fulfillments []appie.Fulfillment, orderID int, change func() error) error {
	found := findFulfillment(fulfillments, strconv.Itoa(orderID))
	if found == nil {
		return fmt.Errorf("order %d not found in open orders", orderID)
	}
	if found.IsAfterCutOff {
		return fmt.Errorf("order %d can no longer be changed (closed at %s)", orderID, found.ClosingDateTime)
	}

	reopen := found.Status != string(appie.FulfillmentReopened)
	if reopen {
		if err := client.ReopenOrder(ctx, orderID); err != nil {
			return fmt.Errorf("failed to reopen order: %w", err)
		}
	}
	client.SetOrderID(orderID)

	err := change()
	if err != nil && reopen {
		// Also after Ctrl-C, because a reopened order is not submitted.
		revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		revertErr := client.RevertOrder(revertCtx, orderID)
		if revertErr == nil {
			fmt.Fprintf(stderr, "Order %d is back to its submitted state.\n", orderID) //nolint:errcheck
			return err
		}
		err = errors.Join(err, revertErr)
	}
	fmt.Fprintf(stderr, "Order %d is reopened. Submit it again in the AH app, and check there which changes were saved.\n", orderID) //nolint:errcheck
	return err
}

// orderTotals returns the total and discount from the order summary, or else from
// the fulfillment.
func orderTotals(order *appie.Order, f *appie.Fulfillment) (total, discount float64) {
	total, discount = order.TotalPrice, order.TotalDiscount
	if total == 0 && f != nil && f.TotalPrice > 0 {
		total = f.TotalPrice
		if subtotal := order.Subtotal(); subtotal > total {
			discount = subtotal - total
		}
	}
	return total, discount
}

// restOrderDetail is a FulfillmentDetail without the fields that are unknown for a
// REST order. Its own fields replace the embedded ones in the JSON.
type restOrderDetail struct {
	*appie.FulfillmentDetail
	Cancellable *bool    `json:"cancellable,omitempty"` // never known
	Discount    *float64 `json:"discount,omitempty"`
	TotalPrice  *float64 `json:"totalPrice,omitempty"`
}

// orderToDetail converts a REST order, so order show --json has one format. f is
// nil for an order that is not submitted.
func orderToDetail(order *appie.Order, f *appie.Fulfillment, orderID int) restOrderDetail {
	d := restOrderDetail{FulfillmentDetail: &appie.FulfillmentDetail{
		OrderID:             orderID,
		PriceBeforeDiscount: order.Subtotal(),
		OrderLines:          make([]appie.OrderLine, 0, len(order.Items)),
	}}
	// AH has no order summary for most submitted orders.
	if total, discount := orderTotals(order, f); total > 0 {
		d.TotalPrice, d.Discount = &total, &discount
	}
	if f != nil {
		d.ClosingDateTime, d.Reopenable, d.Delivery = f.ClosingDateTime, f.Reopenable, f.Delivery
		d.Delivery.Status = f.Status
	} else {
		d.Delivery.Status = order.State
	}
	for _, item := range order.Items {
		p := &appie.OrderLineProduct{ID: item.ProductID}
		if item.Product != nil {
			p.Title = item.Product.Title
			p.Brand = item.Product.Brand
			p.SalesUnitSize = item.Product.UnitSize
			p.Category = item.Product.Category
			p.CurrentPrice = item.Product.Price.Now
			p.WasPrice = item.Product.Price.Was
			p.ListPrice = max(p.CurrentPrice, p.WasPrice)
			if len(item.Product.Images) > 0 {
				p.ImageURL = item.Product.Images[0].URL
			}
		}
		d.OrderLines = append(d.OrderLines, appie.OrderLine{Quantity: item.Quantity, Product: p})
	}
	return d
}

func printOrder(order *appie.Order, f *appie.Fulfillment) error {
	fmt.Printf("Order %s  %s\n", order.ID, order.State)

	if f != nil {
		delivery := f.Delivery.Slot.DateDisplay
		if f.Delivery.Slot.TimeDisplay != "" {
			delivery += "  " + f.Delivery.Slot.TimeDisplay
		}
		fmt.Printf("Delivery: %s\n", delivery)
	}
	fmt.Println()

	if len(order.Items) == 0 {
		fmt.Println("No items")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, item := range order.Items {
		// Always show undiscounted price per line
		unitPrice := item.Product.Price.Now
		if item.Product.Price.Was > 0 {
			unitPrice = item.Product.Price.Was
		}
		linePrice := float64(item.Quantity) * unitPrice

		bonus := ""
		if item.Product.BonusMechanism != "" {
			bonus = "  " + item.Product.BonusMechanism
		}
		fmt.Fprintf(w, "  %d\t%s\t%s\t%d\t%6.2f%s\n", item.ProductID, item.Product.Title, item.Product.UnitSize, item.Quantity, linePrice, bonus)
	}

	total, discount := orderTotals(order, f)

	fmt.Fprintf(w, "\t\t\t\t──────\n")
	if discount > 0 {
		fmt.Fprintf(w, "\t\t\t\t-%5.2f  bonus\n", discount)
	}
	fmt.Fprintf(w, "\t\t\t%d items\t%6.2f\n", len(order.Items), total)
	return w.Flush()
}

// list subcommand

type orderListCommand struct {
	Open   bool `long:"open" description:"Show open orders (default)"`
	Closed bool `long:"closed" description:"Show closed/delivered orders"`
	All    bool `long:"all" description:"Show both open and closed orders"`
	Limit  int  `short:"n" long:"limit" default:"25" description:"Number of orders to show"`
	JSON   bool `long:"json" description:"Output JSON"`
}

func (cmd *orderListCommand) Execute(args []string) error {
	count := 0
	for _, b := range []bool{cmd.Open, cmd.Closed, cmd.All} {
		if b {
			count++
		}
	}
	if count > 1 {
		return fmt.Errorf("--open, --closed, and --all are mutually exclusive")
	}

	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	if cmd.All {
		open, err := client.GetFulfillments(ctx, appie.WithSize(cmd.Limit))
		if err != nil {
			return fmt.Errorf("failed to get open orders: %w", err)
		}
		closed, err := client.GetFulfillments(ctx, appie.WithStatus(appie.FulfillmentClosed), appie.WithSize(cmd.Limit))
		if err != nil {
			return fmt.Errorf("failed to get closed orders: %w", err)
		}
		all := append(open, closed...)
		if cmd.JSON {
			return printJSON(os.Stdout, all)
		}
		if len(all) == 0 {
			fmt.Println("No orders found")
			return nil
		}
		return printFulfillmentList(all)
	}

	var opts []appie.FulfillmentOption
	emptyMsg := "No open orders"
	if cmd.Closed {
		opts = append(opts, appie.WithStatus(appie.FulfillmentClosed))
		emptyMsg = "No closed orders"
	}
	opts = append(opts, appie.WithSize(cmd.Limit))

	fulfillments, err := client.GetFulfillments(ctx, opts...)
	if err != nil {
		return fmt.Errorf("failed to get orders: %w", err)
	}
	if cmd.JSON {
		return printJSON(os.Stdout, fulfillments)
	}
	if len(fulfillments) == 0 {
		fmt.Println(emptyMsg)
		return nil
	}
	return printFulfillmentList(fulfillments)
}

// show subcommand

type orderShowCommand struct {
	JSON bool `long:"json" description:"Output JSON"`
	Args struct {
		OrderID int `positional-arg-name:"order-id" required:"true"`
	} `positional-args:"yes"`
}

func (cmd *orderShowCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	fulfillments, err := client.GetFulfillments(ctx)
	if err != nil {
		return fmt.Errorf("failed to get orders: %w", err)
	}

	f := findFulfillment(fulfillments, strconv.Itoa(cmd.Args.OrderID))
	if !hasFulfillmentDetail(f) {
		return showOrderViaREST(ctx, client, f, cmd.Args.OrderID, cmd.JSON)
	}

	detail, err := client.GetFulfillmentDetail(ctx, cmd.Args.OrderID)
	if errors.Is(err, appie.ErrOrderNotFound) {
		// Not submitted yet, such as the active cart.
		return showOrderViaREST(ctx, client, nil, cmd.Args.OrderID, cmd.JSON)
	}
	if err != nil {
		return fmt.Errorf("failed to get order details: %w", err)
	}
	if cmd.JSON {
		return printJSON(os.Stdout, detail)
	}
	return printFulfillmentDetail(os.Stdout, detail)
}

// hasFulfillmentDetail reports whether AH serves the order through the GraphQL
// fulfillment detail. AH splits this by status: for orders that can still change
// (SUBMITTED, REOPENED) we use the REST order details. f is
// the open fulfillment, or nil if the order is not open.
func hasFulfillmentDetail(f *appie.Fulfillment) bool {
	return f == nil || f.Status == string(appie.FulfillmentSubmittedWithETA)
}

func showOrderViaREST(ctx context.Context, client *appie.Client, f *appie.Fulfillment, orderID int, asJSON bool) error {
	order, err := client.GetOrderDetails(ctx, orderID)
	if err != nil {
		return fmt.Errorf("failed to get order details: %w", err)
	}

	client.SetOrderID(orderID)
	if summary, err := client.GetOrder(ctx); err == nil {
		order.TotalPrice = summary.TotalPrice
		order.TotalDiscount = summary.TotalDiscount
	}

	if asJSON {
		return printJSON(os.Stdout, orderToDetail(order, f, orderID))
	}
	return printOrder(order, f)
}

func printFulfillmentDetail(out io.Writer, detail *appie.FulfillmentDetail) error {
	fmt.Fprintf(out, "Order %d  %s\n", detail.OrderID, detail.Delivery.Status)

	if detail.Delivery.Slot.Date != "" {
		delivery := formatNLDate(detail.Delivery.Slot.Date)
		if detail.Delivery.Slot.StartTime != "" {
			delivery += fmt.Sprintf("  %s - %s", detail.Delivery.Slot.StartTime, detail.Delivery.Slot.EndTime)
		}
		fmt.Fprintf(out, "Delivery: %s  %s\n", detail.Delivery.Method, delivery)

		if detail.Delivery.Address.Street != "" {
			fmt.Fprintf(out, "Address:  %s %d%s, %s %s\n",
				detail.Delivery.Address.Street,
				detail.Delivery.Address.HouseNumber,
				detail.Delivery.Address.HouseNumberExtra,
				detail.Delivery.Address.PostalCode,
				detail.Delivery.Address.City,
			)
		}
		if detail.InvoiceID != "" {
			fmt.Fprintf(out, "Invoice:  %s\n", detail.InvoiceID)
		}
	}
	fmt.Fprintln(out)

	if len(detail.OrderLines) == 0 {
		fmt.Fprintln(out, "No items")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	var subtotal float64
	for _, ol := range detail.OrderLines {
		// AllocatedQuantity is only final once the order has been delivered.
		qty, qtyText := ol.Quantity, strconv.Itoa(ol.Quantity)
		if detail.Delivery.Status == string(appie.FulfillmentDelivered) && ol.AllocatedQuantity != ol.Quantity {
			qty, qtyText = ol.AllocatedQuantity, fmt.Sprintf("%d/%d", ol.AllocatedQuantity, ol.Quantity)
		}
		if ol.Product == nil {
			fmt.Fprintf(w, "  \t(product no longer available)\t\t%s\t\n", qtyText)
			continue
		}
		linePrice := float64(qty) * ol.Product.CurrentPrice
		subtotal += linePrice
		fmt.Fprintf(w, "  %d\t%s\t%s\t%s\t%6.2f\n",
			ol.Product.ID, ol.Product.Title, ol.Product.SalesUnitSize, qtyText, linePrice)
	}

	fmt.Fprintf(w, "\t\t\t\t──────\n")
	total := detail.TotalPrice
	switch status := appie.FulfillmentStatus(detail.Delivery.Status); {
	case total == 0 && status != appie.FulfillmentDelivered && status != appie.FulfillmentCancelled:
		total = subtotal // open orders can have no total yet
	default:
		// The line prices are not the prices paid, so show AH's own figures.
		other := total - (detail.PriceBeforeDiscount - detail.Discount)
		hasOther := math.Abs(other) >= 0.005
		if detail.Discount > 0 || hasOther {
			fmt.Fprintf(w, "\t\t\t\t%6.2f  before discount\n", detail.PriceBeforeDiscount)
		}
		if detail.Discount > 0 {
			fmt.Fprintf(w, "\t\t\t\t-%5.2f  bonus\n", detail.Discount)
		}
		if hasOther {
			fmt.Fprintf(w, "\t\t\t\t%6.2f  other costs\n", other)
		}
	}
	fmt.Fprintf(w, "\t\t\t%d items\t%6.2f\n", len(detail.OrderLines), total)
	if err := w.Flush(); err != nil {
		return err
	}
	if detail.Delivery.Status == string(appie.FulfillmentDelivered) {
		fmt.Fprintln(out, "\nProducts are listed at current prices, which can differ from what you paid.")
	}
	return nil
}

// add subcommand

type orderAddCommand struct {
	Args struct {
		OrderID int    `positional-arg-name:"order-id" required:"true"`
		Product string `positional-arg-name:"product" required:"true"`
	} `positional-args:"yes"`
	Quantity int `short:"n" long:"quantity" default:"1" description:"Quantity to add"`
}

func (cmd *orderAddCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	fulfillments, err := client.GetFulfillments(ctx)
	if err != nil {
		return fmt.Errorf("failed to get orders: %w", err)
	}

	orderID := cmd.Args.OrderID
	product := cmd.Args.Product
	qty := cmd.Quantity

	// If numeric, use as product ID directly
	productID, err := strconv.Atoi(product)
	if err != nil {
		// Search for the product
		products, err := client.SearchProducts(ctx, product, 15)
		if err != nil {
			return fmt.Errorf("search failed: %w", err)
		}
		if len(products) == 0 {
			return fmt.Errorf("no products found for %q", product)
		}
		if len(products) > 1 {
			printProducts(products)
			return fmt.Errorf("multiple matches for %q, specify product ID", product)
		}
		productID = products[0].ID
		fmt.Printf("Found: %s\n", products[0].Title)
	}

	// Last, so a failed product search does not reopen the order.
	err = changeOrder(ctx, os.Stderr, client, fulfillments, orderID, func() error {
		return client.AddToOrder(ctx, []appie.OrderItem{{ProductID: productID, Quantity: qty}})
	})
	if err != nil {
		return err
	}

	fmt.Printf("Added %dx %d to order %d\n", qty, productID, orderID)
	return nil
}

// remove subcommand

type orderRemoveCommand struct {
	Args struct {
		OrderID   int `positional-arg-name:"order-id" required:"true"`
		ProductID int `positional-arg-name:"product-id" required:"true"`
	} `positional-args:"yes"`
}

func (cmd *orderRemoveCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	fulfillments, err := client.GetFulfillments(ctx)
	if err != nil {
		return fmt.Errorf("failed to get orders: %w", err)
	}

	orderID := cmd.Args.OrderID
	productID := cmd.Args.ProductID
	err = changeOrder(ctx, os.Stderr, client, fulfillments, orderID, func() error {
		return client.RemoveFromOrder(ctx, productID)
	})
	if err != nil {
		return err
	}

	fmt.Printf("Removed %d from order %d\n", productID, orderID)
	return nil
}

// orderSetup creates an authenticated client and context.
func orderSetup() (context.Context, *appie.Client, error) {
	client, err := appie.NewWithConfig(globalOpts.Config, clientOpts()...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load config: %w", err)
	}

	if !client.IsAuthenticated() {
		return nil, nil, fmt.Errorf("not authenticated, run 'appie login' first")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	_ = cancel // cleaned up when process exits
	return ctx, client, nil
}
