package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"text/tabwriter"

	appie "github.com/gwillem/appie-go"
)

type productCommand struct {
	Search productSearchCommand `command:"search" description:"Search for products"`
}

type productSearchCommand struct {
	Args struct {
		Query string `positional-arg-name:"query" required:"true"`
	} `positional-args:"yes"`
	Limit limitFlag `short:"n" long:"limit" default:"20" description:"Max number of results"`
	Bonus bool      `long:"bonus" description:"Only show products on bonus/promotion"`
	JSON  bool      `long:"json" description:"Output JSON"`
}

func (cmd *productSearchCommand) Execute(args []string) error {
	ctx, client, err := orderSetup()
	if err != nil {
		return err
	}

	products, err := client.SearchProductsFiltered(ctx, appie.SearchOptions{
		Query: cmd.Args.Query,
		Limit: int(cmd.Limit) + 1,
		Bonus: cmd.Bonus,
	})
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}
	products, notice := limitTo(os.Stderr, products, cmd.Limit)
	defer notice()
	sortByPrice(products)
	if cmd.JSON {
		return printJSON(os.Stdout, products)
	}
	if len(products) == 0 {
		fmt.Println("No products found")
		return nil
	}

	printProducts(products)
	return nil
}

// sortByPrice sorts products by price, low to high.
func sortByPrice(products []appie.Product) {
	slices.SortStableFunc(products, func(a, b appie.Product) int {
		return cmp.Compare(a.Price.Now, b.Price.Now)
	})
}

func printProducts(products []appie.Product) {
	sortByPrice(products)
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, p := range products {
		bonus := ""
		if p.BonusMechanism != "" {
			bonus = p.BonusMechanism
		}
		fmt.Fprintf(w, "  %d\t%s\t%s\t€%.2f\t%s\n", p.ID, p.Title, p.UnitSize, p.Price.Now, bonus)
	}
	w.Flush()
}
