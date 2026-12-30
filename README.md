![appie gopher](doc/appie.png)

# appie-go

Go client library for the Albert Heijn mobile API.

[![Go Reference](https://pkg.go.dev/badge/github.com/gwillem/appie-go.svg)](https://pkg.go.dev/github.com/gwillem/appie-go)

## Installation

```bash
go get github.com/gwillem/appie-go
```

## Quick Start

### Anonymous Access (No Login)

Browse products without authentication:

```go
package main

import (
    "context"
    "fmt"
    "log"

    appie "github.com/gwillem/appie-go"
)

func main() {
    client := appie.New()
    ctx := context.Background()

    // Get anonymous token for product browsing
    if err := client.GetAnonymousToken(ctx); err != nil {
        log.Fatal(err)
    }

    // Search for products
    products, err := client.SearchProducts(ctx, "hagelslag", 5)
    if err != nil {
        log.Fatal(err)
    }

    for _, p := range products {
        fmt.Printf("%s - €%.2f\n", p.Title, p.Price.Now)
    }
}
```

### Authenticated Access

For orders, shopping lists, and member data, use `Login()` which handles the
full browser-based OAuth flow automatically:

```go
client, err := appie.NewWithConfig(".appie.json")

ctx := context.Background()

if err := client.Login(ctx); err != nil {
    log.Fatal(err)
}
// Tokens are auto-saved when configPath is set
```

Expired access tokens are automatically refreshed using the stored refresh token.

### Order History

Retrieve past (closed) orders with full product details:

```go
// List last 25 delivered orders
orders, err := client.GetOrderHistory(ctx, 25)
for _, o := range orders {
    fmt.Printf("%s  €%.2f\n", o.Delivery.Slot.Date, o.TotalPrice)
}

// Full detail of a specific order (products, address, invoice)
detail, err := client.GetFulfillmentDetail(ctx, 387946303)
for _, line := range detail.OrderLines {
    if line.Product != nil {
        fmt.Printf("%dx %s\n", line.AllocatedQuantity, line.Product.Title)
    }
}
```

### Receipts (Kassabonnen)

Retrieve in-store purchase receipts:

```go
// Get all receipts
receipts, err := client.GetReceipts(ctx)
for _, r := range receipts {
    fmt.Printf("%s: €%.2f\n", r.Date, r.TotalAmount)
}

// Get receipt details with items, discounts, and payments
receipt, err := client.GetReceipt(ctx, receipts[0].TransactionID)
for _, item := range receipt.Items {
    fmt.Printf("  %s x%d - €%.2f\n", item.Description, item.Quantity, item.Amount)
}
```

## API Reference

See [pkg.go.dev/github.com/gwillem/appie-go](https://pkg.go.dev/github.com/gwillem/appie-go) for full documentation.

## CLI

Install the `appie` command:

```bash
go install github.com/gwillem/appie-go/cmd/appie@latest
```

Usage:

```bash
# Login to Albert Heijn (opens browser for OAuth)
appie login

# Search products
appie product search "pindakaas"
appie product search --bonus "kaas"   # only bonus products

# Last-chance bargains (laatste kans koopjes)
appie koopje list --postcode 3521GZ   # by postal code

# Receipts
appie receipt list                     # list recent receipts
appie receipt show <transaction-id>    # show items, discounts, payment
appie receipt download <transaction-id> # save as PDF
appie receipt delete <transaction-id>  # delete, after confirmation

# Orders
appie order list                       # list open orders
appie order list --status closed       # show delivered and cancelled orders
appie order list --all                 # show open + closed orders
appie order show <order-id>            # show order contents
appie order add <order-id> <product>   # add product (by ID or search term)
appie order remove <order-id> <product-id> # remove product

# Shopping lists
appie shoplist list                    # list all shopping lists
appie shoplist show <list-id>          # show items in a list
appie shoplist add <list-id> <product> # add product (by ID or search term)
appie shoplist remove <list-id> <product-id> # remove product

# JSON output, for every list, show and search command
appie order list --json | jq '.[].orderId'
```

Config is stored at `~/.config/appie/config.json` (or `$XDG_CONFIG_HOME/appie/config.json`). Override with `-c`.

For Albert Heijn Belgium (ah.be), log in with `appie --site be login`. The site is saved in the config, so later commands use ah.be without the flag.

## Notes

- Rate limiting may apply. AH does not send back-off headers, so the practical rate limit is unknown.
- **Server-side state:** Albert Heijn maintains an "active order" on the server, which determines the delivery date context for bonus promo visibility. When you call `ReopenOrder`, that order becomes the active one. Always call `RevertOrder` when done to avoid the account being stuck in a future order with incorrect bonus promos.

## Projects using appie-go

- [ah-mcp](https://github.com/mrserzhan/ah-mcp) — MCP server for controlling Albert Heijn from Claude and other AI assistants
- [openclaw-skill-albert-heijn](https://github.com/markooms/openclaw-skill-albert-heijn) — OpenClaw skill that turns your AI assistant into a personal grocery planner
- [weekmenu-docker](https://github.com/beninhos/weekmenu-docker) — Dockerized weekly menu planner with Albert Heijn integration

## License

AGPLv3
