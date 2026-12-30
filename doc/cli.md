# CLI Interface

## Global options

```
appie [options] <command>

  -c, --config PATH    Config file (default: ~/.config/appie/config.json)
  -v, --verbose        Verbose output
```

## Command conventions

Commands have the form `appie <noun> <verb>`:

```
appie <noun>                               Show the available commands
appie <noun> list [flags]                  List items, with their IDs
appie <noun> show <id>                     Show one item
appie <noun> add <id> <product> [flags]    Add a product to an order or list
appie <noun> remove <id> <product-id>      Remove a product from an order or list
```

- Every command has one name, without aliases or abbreviations.
- IDs must be specified in full (order IDs are integers, list IDs are UUIDs).
- `<product>` can be a numeric product ID or a search term (resolved to a single match).
- Unexpected arguments are an error.
- When `-n/--limit` cuts off a list, a message on stderr says so.
- Exit codes: 0 ok (also for an empty list), 1 error, 3 not found, 4 not logged in.
- Commands that read data (`list`, `show`, `search`) take `--json`. It prints a JSON array for `list` and `search` and one object for `show`, with the field names of the Go types in `types.go` and `koopjes.go`. An empty result is `[]`. `order show` leaves out `cancellable`, `discount` and `totalPrice` when AH does not return them, and `allocatedQuantity` only has a meaning for delivered orders.

```
$ appie order list --json | jq -r '.[] | [.orderId, .delivery.slot.date] | @tsv'
1234567	2025-04-15
1234590	2025-04-18
```

## Commands

### `login`

Open browser for AH OAuth login.

### `product`

#### `product search <query>`

Search products by name. Results sorted by price (low to high). Use product IDs with `order add` or `shoplist add`.

```
  -n, --limit NUM    Max results (default: 20)
      --bonus        Only show products on bonus/promotion
```

```
$ appie product search "pindakaas"
  192450  AH Biologisch pindakaas          350 g  €2.89
  371880  AH Pindakaas naturel             600 g  €3.59
  204835  Calvé Pindakaas                  650 g  €4.49
  ...
```

### `receipt`

#### `receipt list [-n NUM]`

List recent receipts.

```
  -n, --limit NUM    Number of receipts to show (default: 20)
```

```
$ appie receipt list
TXN-ABC123           2025-02-21T14:30:00  42.50
TXN-DEF456           2025-02-18T10:15:00  87.30
...
```

#### `receipt show <transaction-id>`

Show items for a specific receipt.

```
$ appie receipt show TXN-ABC123
Receipt TXN-ABC123
Date:  2025-02-21T14:30:00

  2x AH Halfvolle melk               3.78
     AH Pindakaas naturel            3.59
     Brinta Origineel                 2.49

     Bonus korting                   -1.20
                                     ------
     PIN                             42.50
```

#### `receipt download <transaction-id> [-o PATH]`

Download a receipt as PDF.

```
  -o, --output PATH    Output file path (default: <transaction-id>.pdf)
```

#### `receipt delete <transaction-id> [-y]`

Delete a receipt. This cannot be undone, so it asks for confirmation first. Without a terminal, `--yes` is required.

```
  -y, --yes    Do not ask for confirmation
```

```
$ appie receipt delete TXN-ABC123
Delete receipt TXN-ABC123 (2025-02-21T14:30:00, 42.50)? This cannot be undone. [y/N] y
Deleted receipt TXN-ABC123
```

### `order`

#### `order list [--status open|closed] [--all] [-n NUM]`

List orders. Defaults to open orders.

```
      --status STATUS    Show open (default) or closed orders. Closed is delivered or cancelled
      --all              Show both open and closed
  -n, --limit NUM    Number of orders to show (default: 25)
```

```
$ appie order list --status closed -n 5
  Order      Status     Delivery                              Total
  1234500  DELIVERED  dinsdag 1 april 2025  18:00-20:00      63.40
  1234520  DELIVERED  dinsdag 8 april 2025  08:00-10:00      91.10
  ...
```

#### `order show <order-id>`

Show the full contents of an order. For closed orders, includes delivery address and invoice ID. Open orders show the live order with current prices. For delivered orders the total is what AH charged, with the discount and other costs listed separately. Products are listed at current prices, because AH does not return the prices paid.

```
$ appie order show 1234500
Order 1234500  DELIVERED
Delivery: HOME_DELIVERY  dinsdag 1 april 2025  18:00 - 20:00
Address:  Keizersgracht 42B, 1234AB Amsterdam
Invoice:  1234500-00456

  164358  AH Oranje zoete aardappel  1 kg  2   7.58
  ...
```

#### `order add <order-id> <product> [-q NUM]`

Add a product to an order. `<product>` can be a numeric product ID or a search term. The order is reopened, and `appie` cannot submit it: submit it again in the AH app. If the change fails, a submitted order is put back to its submitted state. Orders past their cut-off time are refused.

```
  -q, --quantity NUM    Quantity to add (default: 1)
```

```
$ appie order add 1234567 371880
Added 1x 371880 to order 1234567

$ appie order add 1234567 371880 -q 3
Added 3x 371880 to order 1234567

$ appie order add 1234567 "halfvolle melk"
Found: AH Halfvolle melk
Added 1x 12345 to order 1234567

$ appie order add 1234567 "hagelslag puur"
  32786   AH Hagelslag puur                            250 g    €2.59
  55732   AH Chocoladepasta puur                       400 g    €2.69
  465752  AH Hagelslag xl puur                         600 g    €2.99
  1608    AH Hagelslag puur                            600 g    €2.99
  ...
multiple matches for "hagelslag puur", specify product ID
```

#### `order remove <order-id> <product-id>`

Remove a product from an order. The order is reopened, and `appie` cannot submit it: submit it again in the AH app. If the change fails, a submitted order is put back to its submitted state. Orders past their cut-off time are refused.

```
$ appie order remove 1234567 371880
Removed 371880 from order 1234567
```

### `koopje`

#### `koopje list --postcode CODE`

Show last-chance bargains (laatste kans koopjes) at the nearest AH store. These are products nearing their best-before date with markdown pricing.

```
$ appie koopje list --postcode 3521GZ
Vondellaan 200, Utrecht

  AH Krulslamelange                   100 g   1.39 → 0.83  -40%  ×1  2026-03-08
  AH Kokosbowl Thaise stijl          4 pers   5.89 → 1.77  -70%  ×1  2026-03-08
  innocent Wake up shot               80 ml   1.99 → 0.60  -70%  ×7  2026-03-09
  Campina Volle yoghurt                 1 l   1.95 → 0.59  -70%  ×2  2026-03-09
  ...
```

### `shoplist`

#### `shoplist list`

List your shopping lists.

```
$ appie shoplist list
  a1b2c3d4-e5f6-7890-abcd-ef1234567890  Boodschappen  12 items
  e5f6a7b8-c9d0-1234-5678-abcdef012345  Weekmenu       5 items
```

#### `shoplist show <list-id>`

Show the products in a list, with their product IDs.

```
$ appie shoplist show a1b2c3d4-e5f6-7890-abcd-ef1234567890
Boodschappen (2 items)

  12345   AH Halfvolle melk     1 L    1  €1.89
  371880  AH Pindakaas naturel  600 g  2  €3.59
```

#### `shoplist add <list-id> <product> [-q NUM]`

Add a product to a list. `<product>` can be a numeric product ID or a search term. It will overwrite any existing product quantities.

```
  -q, --quantity NUM    Quantity to add (default: 1)
```

```
$ appie shoplist add a1b2c3d4-e5f6-7890-abcd-ef1234567890 371880
Added 1x 371880 to Boodschappen

$ appie shoplist add a1b2c3d4-e5f6-7890-abcd-ef1234567890 "pindakaas"
Found: AH Pindakaas naturel
Added 1x 371880 to Boodschappen
```

#### `shoplist remove <list-id> <product-id>`

Remove a product from a list.

```
$ appie shoplist remove a1b2c3d4-e5f6-7890-abcd-ef1234567890 371880
Removed 371880 from Boodschappen
```
