# CLI Interface

## Global options

```
appie [options] <command>

  -c, --config PATH    Config file (default: ~/.config/appie/config.json)
  -v, --verbose        Verbose output
```

## Command conventions

All resource commands follow a consistent pattern:

```
appie <resource>                              Overview (list all)
appie <resource> show <target>                Detail view for one item
appie <resource> add <target> <item> [flags]  Add item to target
appie <resource> rm <target> <item>           Remove item from target
```

- Bare command always shows an overview/list, including IDs for use with subcommands.
- Mutations always require an explicit target ID as the first positional arg.
- `<target>` IDs must be specified in full (order IDs are integers, list IDs are UUIDs).
- `<item>` can be a numeric product ID or a search term (resolved to a single match).

## Commands

### `login`

Open browser for AH OAuth login.

### `search <query>`

Search products by name. Results sorted by price (low to high). Use product IDs with `order add` or `list add`.

```
  -n, --limit NUM    Max results (default: 20)
      --bonus        Only show products on bonus/promotion
```

```
$ appie search "pindakaas"
  192450  AH Biologisch pindakaas          350 g  €2.89
  371880  AH Pindakaas naturel             600 g  €3.59
  204835  Calvé Pindakaas                  650 g  €4.49
  ...
```

### `bonus`

List bonus (promotion) products. Defaults to today.

```
  -d, --date DATE    Bonus date in YYYY-MM-DD format (default: today)
  -s, --spotlight    Show only spotlight/featured deals
```

```
$ appie bonus
Bonus week 21 feb - 27 feb

Product                          Was    Now    Discount
AH Verse pizza               →  4.99   3.49   30% korting
Alle Hak 370-720ml           →  2.19   1.09   2e halve prijs
Dove Douchegel 250ml         →  3.29   1.99   1+1 gratis
...
(247 products)
```

### `receipt`

List recent receipts.

```
  -n NUM    Number of recent receipts (default: 20)
```

```
$ appie receipt
2025-02-21T14:30:00  TXN-ABC123   42.50
2025-02-18T10:15:00  TXN-DEF456   87.30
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

### `order`

Shorthand for `order list` — shows open orders by default.

```
$ appie order
  Order      Status     Delivery                                    Total
  1234567  SUBMITTED  dinsdag 15 april 2025  18:00-20:00            87.30
  1234590  SUBMITTED  vrijdag 18 april 2025  08:00-10:00            42.15
```

#### `order list [--open] [--closed] [--all] [-n NUM]`

List orders. Defaults to open orders.

```
  --open      Show open orders (default)
  --closed    Show closed/delivered orders
  --all       Show both open and closed
  -n NUM      Number of orders to show (default: 25)
```

```
$ appie order list --closed -n 5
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

#### `order add <order-id> <product> [-n quantity]`

Add a product to an order. `<product>` can be a numeric product ID or a search term. The order is reopened, and `appie` cannot submit it: submit it again in the AH app. If the change fails, a submitted order is put back to its submitted state. Orders past their cut-off time are refused.

```
  -n, --quantity NUM    Quantity to add (default: 1)
```

```
$ appie order add 1234567 371880
Added 1x 371880 to order 1234567

$ appie order add 1234567 371880 -n 3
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

### `koopjes <postcode>`

Show last-chance bargains (laatste kans koopjes) at the nearest AH store. These are products nearing their best-before date with markdown pricing.

```
$ appie koopjes 3521GZ
Vondellaan 200, Utrecht

  AH Krulslamelange                   100 g   1.39 → 0.83  -40%  ×1  2026-03-08
  AH Kokosbowl Thaise stijl          4 pers   5.89 → 1.77  -70%  ×1  2026-03-08
  innocent Wake up shot               80 ml   1.99 → 0.60  -70%  ×7  2026-03-09
  Campina Volle yoghurt                 1 l   1.95 → 0.59  -70%  ×2  2026-03-09
  ...
```

### `list`

Show shopping lists overview.

```
$ appie list
  a1b2c3d4-e5f6-7890-abcd-ef1234567890  Boodschappen  12 items
  e5f6a7b8-c9d0-1234-5678-abcdef012345  Weekmenu       5 items
```

#### `list show <list-id>`

Show items in a list. Items are numbered for use with `list rm`.

```
$ appie list show a1b2c3d4-e5f6-7890-abcd-ef1234567890
Boodschappen (12 items)

 1  AH Halfvolle melk       1 L    1  €1.89
 2  AH Pindakaas naturel    600 g  2  €3.59
 3  kaas                           1
```

#### `list add <list-id> <product> [-n quantity]`

Add a product to a list. `<product>` can be a numeric product ID or a search term. It will overwrite any existing product quantities.

```
  -n, --quantity NUM    Quantity to add (default: 1)
```

```
$ appie list add a1b2c3d4-e5f6-7890-abcd-ef1234567890 371880
Added 1x 371880 to Boodschappen

$ appie list add a1b2c3d4-e5f6-7890-abcd-ef1234567890 "pindakaas"
Found: AH Pindakaas naturel
Added 1x 371880 to Boodschappen
```

#### `list rm <list-id> <product>`

Remove an item by its line number from `list show` output. If there are more products, remove all of them.

```
$ appie list rm a1b2c3d4-e5f6-7890-abcd-ef1234567890 3
Removed #3 (kaas) from Boodschappen
```
