package main

import (
	"fmt"
	"os"
	"text/tabwriter"

	appie "github.com/gwillem/appie-go"
)

type koopjeCommand struct {
	List koopjeListCommand `command:"list" description:"List last-chance bargains at the nearest store"`
}

type koopjeListCommand struct {
	PostalCode string `long:"postcode" required:"true" description:"Postal code (e.g. 3521GZ)"`
	JSON       bool   `long:"json" description:"Output JSON"`
}

func (cmd *koopjeListCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	stores, err := client.SearchStores(ctx, cmd.PostalCode)
	if err != nil {
		return fmt.Errorf("store search failed: %w", err)
	}
	if len(stores) == 0 {
		return fmt.Errorf("store near %q %w", cmd.PostalCode, appie.ErrNotFound)
	}

	store := stores[0]
	fmt.Fprintf(os.Stderr, "%s %s, %s\n\n",
		store.Address.Street, store.Address.HouseNumber, store.Address.City)

	bargains, err := client.GetBargains(ctx, store.ID)
	if err != nil {
		return fmt.Errorf("failed to get bargains: %w", err)
	}

	if cmd.JSON {
		return printJSON(os.Stdout, bargains)
	}
	if len(bargains) == 0 {
		fmt.Println("No bargains available at this store right now.")
		return nil
	}

	printBargains(bargains)
	return nil
}

func printBargains(bargains []appie.Bargain) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, b := range bargains {
		fmt.Fprintf(w, "  %s\t%s\t%s → %s\t-%g%%\t×%d\t%s\n",
			b.Product.Title,
			b.Product.UnitSize,
			b.PriceWas, b.PriceNow,
			b.MarkdownPercentage,
			b.Stock,
			b.ExpirationDate,
		)
	}
	w.Flush()
}
