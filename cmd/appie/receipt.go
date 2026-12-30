package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	appie "github.com/gwillem/appie-go"
	"github.com/mattn/go-isatty"
)

// trimMillis strips sub-second precision from a timestamp string (e.g. ".000" in "T14:30:00.000").
func trimMillis(s string) string {
	if before, _, ok := strings.Cut(s, "."); ok {
		return before
	}
	return s
}

type receiptCommand struct {
	List     receiptListCommand     `command:"list" description:"List recent receipts"`
	Show     receiptShowCommand     `command:"show" description:"Show items for a receipt"`
	Download receiptDownloadCommand `command:"download" description:"Download a receipt as PDF"`
	Delete   receiptDeleteCommand   `command:"delete" description:"Delete a receipt"`
}

// list subcommand

type receiptListCommand struct {
	Limit limitFlag `short:"n" long:"limit" default:"20" description:"Number of receipts to show"`
	JSON  bool      `long:"json" description:"Output JSON"`
}

func (cmd *receiptListCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}
	return listReceipts(ctx, client, cmd.Limit, cmd.JSON)
}

func listReceipts(ctx context.Context, client *appie.Client, limit limitFlag, asJSON bool) error {
	var receipts []appie.Receipt
	for r, err := range client.Receipts(ctx) {
		if err != nil {
			return fmt.Errorf("failed to get receipts: %w", err)
		}
		if receipts = append(receipts, r); len(receipts) > int(limit) {
			break
		}
	}
	receipts, notice := limitTo(os.Stderr, receipts, limit)
	defer notice()

	if asJSON {
		return printJSON(os.Stdout, receipts)
	}
	if len(receipts) == 0 {
		fmt.Println("No receipts found")
		return nil
	}
	for _, r := range receipts {
		fmt.Printf("%-20s %s %6.2f\n", r.TransactionID, trimMillis(r.Date), r.TotalAmount)
	}
	return nil
}

// findReceipt looks up a receipt in the list, which has its date and total.
func findReceipt(ctx context.Context, client *appie.Client, id string) (appie.Receipt, error) {
	for r, err := range client.Receipts(ctx) {
		if err != nil {
			return r, err
		}
		if r.TransactionID == id {
			return r, nil
		}
	}
	return appie.Receipt{}, fmt.Errorf("receipt %q %w", id, appie.ErrNotFound)
}

// receiptError returns a not found error instead of err if the receipt is not in
// the list, because AH gives no reason when a request for a receipt fails.
func receiptError(ctx context.Context, client *appie.Client, id string, err error) error {
	if _, findErr := findReceipt(ctx, client, id); errors.Is(findErr, appie.ErrNotFound) {
		return findErr
	}
	return err
}

// show subcommand

type receiptShowCommand struct {
	JSON bool `long:"json" description:"Output JSON"`
	Args struct {
		TransactionID string `positional-arg-name:"transaction-id" required:"true"`
	} `positional-args:"yes"`
}

func (cmd *receiptShowCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}
	return showReceipt(ctx, client, cmd.Args.TransactionID, cmd.JSON)
}

// download subcommand

type receiptDownloadCommand struct {
	Output string `short:"o" long:"output" description:"Output file path (default: <id>.pdf)"`
	Args   struct {
		TransactionID string `positional-arg-name:"transaction-id" required:"true"`
	} `positional-args:"yes"`
}

func (cmd *receiptDownloadCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	id := cmd.Args.TransactionID
	data, err := client.GetReceiptPDF(ctx, id)
	if err != nil {
		return receiptError(ctx, client, id, err)
	}

	out := cmd.Output
	if out == "" {
		out = id + ".pdf"
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return fmt.Errorf("write pdf: %w", err)
	}
	fmt.Printf("Saved %s (%d bytes)\n", out, len(data))
	return nil
}

// delete subcommand

type receiptDeleteCommand struct {
	Yes  bool `short:"y" long:"yes" description:"Do not ask for confirmation"`
	Args struct {
		TransactionID string `positional-arg-name:"transaction-id" required:"true"`
	} `positional-args:"yes"`
}

func (cmd *receiptDeleteCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}
	return deleteReceipt(ctx, client, cmd.Args.TransactionID, cmd.Yes, isatty.IsTerminal(os.Stdin.Fd()), os.Stdin, os.Stderr)
}

func deleteReceipt(ctx context.Context, client *appie.Client, id string, yes, terminal bool, stdin io.Reader, stderr io.Writer) error {
	r, err := findReceipt(ctx, client, id)
	if err != nil {
		return err
	}
	if !yes {
		if !terminal {
			return errors.New("cannot ask for confirmation without a terminal, use --yes to delete")
		}
		fmt.Fprintf(stderr, "Delete receipt %s (%s, %.2f)? This cannot be undone. [y/N] ", id, trimMillis(r.Date), r.TotalAmount) //nolint:errcheck
		answer, err := readLine(ctx, stdin)
		if err != nil {
			return err
		}
		if answer = strings.ToLower(answer); answer != "y" && answer != "yes" {
			return errors.New("receipt not deleted")
		}
	}
	if err := client.DeleteReceipts(ctx, id); err != nil {
		return err
	}
	fmt.Printf("Deleted receipt %s\n", id)
	return nil
}

// readLine reads one line, or stops when ctx is cancelled: Ctrl-C does not
// interrupt the read itself. The end of the input counts as an empty line.
func readLine(ctx context.Context, r io.Reader) (string, error) {
	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := bufio.NewReader(r).ReadString('\n')
		ch <- result{strings.TrimSpace(line), err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-ch:
		if res.err != nil && !errors.Is(res.err, io.EOF) {
			return "", res.err
		}
		return res.line, nil
	}
}

func showReceipt(ctx context.Context, client *appie.Client, id string, asJSON bool) error {
	receipt, err := client.GetReceipt(ctx, id)
	if err != nil {
		return receiptError(ctx, client, id, fmt.Errorf("failed to get receipt: %w", err))
	}

	// The receipt itself has no date and total, so look them up in the list.
	for _, p := range receipt.Payments {
		receipt.TotalAmount += p.Amount
	}
	if r, err := findReceipt(ctx, client, id); err != nil {
		fmt.Fprintf(os.Stderr, "failed to look up the receipt date and total: %v\n", err)
	} else {
		receipt.Date, receipt.TotalAmount = r.Date, r.TotalAmount
	}
	if asJSON {
		return printJSON(os.Stdout, receipt)
	}

	fmt.Printf("Receipt %s\n", receipt.TransactionID)
	if receipt.Date != "" {
		fmt.Printf("Date:  %s\n", trimMillis(receipt.Date))
	}
	fmt.Println()

	var subtotal float64
	for _, item := range receipt.Items {
		subtotal += item.Amount
		wi := ""
		if item.WebshopID > 0 {
			wi = fmt.Sprintf("  wi%d", item.WebshopID)
		}
		if item.Quantity > 1 {
			fmt.Printf("  %dx %-30s %6.2f%s\n", item.Quantity, item.Description, item.Amount, wi)
		} else {
			fmt.Printf("     %-30s %6.2f%s\n", item.Description, item.Amount, wi)
		}
	}

	if len(receipt.Discounts) > 0 {
		fmt.Println()
		for _, d := range receipt.Discounts {
			subtotal += d.Amount
			fmt.Printf("     %-30s %6.2f\n", d.Name, d.Amount)
		}
	}

	fmt.Printf("     %-30s ------\n", "")
	for _, p := range receipt.Payments {
		fmt.Printf("     %-30s %6.2f\n", p.Method, p.Amount)
	}

	return nil
}
