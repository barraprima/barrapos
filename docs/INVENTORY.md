# Inventory, ingredients and recipes

This extension covers the Pro menu and saved orders. Apply backend migration
`0017_inventory.sql` before rolling out the clients. Existing items start
untracked. Enter actual opening balances at each outlet. Earlier orders have
no stock movements and are never backfilled.

## Getting started

Owners and managers use **Lainnya → Inventori** on a Pro Android register or
**Kelola usaha → Inventori** on the portal. Android uses the paired outlet.
On the portal choose one outlet within the current business and outlet scope.
Catalog products can be shared, while stock, ingredients and recipes are
independent at each outlet.

- **Produk** tracks finished goods. Set an opening quantity and a low-stock
  threshold for items such as bottled drinks. Once activated, the balance
  stays tracked. Zero stops sales. Manual sold-out flags remain independent.
- **Bahan** creates an ingredient with a unique name at the outlet. Choose
  grams, millilitres or pieces and use whole numbers in that unit throughout.
- **Resep** sets the ingredients for one serving of an existing product.
  For a made-to-order latte, enter 18 g of coffee and 150 ml of milk.
  Leave the finished product untracked for ingredient-only sales. If you
  also track the product, a sale consumes both. Clear all recipe quantities
  and save to stop future ingredient deductions. Options and add-ons use
  the same base recipe.
- **Stok masuk** adds received units. **Stok keluar** subtracts units for
  waste or other losses. **Opname** replaces the balance with a physical
  count. Provide a reason for losses and counts. To adjust just the threshold,
  enter the current count and record the reason. The last 50 movements show
  changes and resulting balances. A positive balance at or below its threshold
  is low. An exhausted recipe also marks a product sold out.

## Order behavior

The register shows how many servings could be made if only that item sold.
For example, 300 ml of milk supports two 150 ml lattes or three 100 ml teas.
One latte and two teas would require 350 ml, so the whole order is rejected.

Saving an order or adding lines to an open bill consumes inventory atomically.
An unpaid order holds that stock until cancellation. Collecting a payment
does not consume stock again. Cancelling an unpaid order restores exactly
the original deductions even after recipe edits. Custom nominal charges
do not consume stock. Refresh to see changes from another register.

## API

Use the prefix `/v1/app/manage` with device and staff credentials, or
`/v1/portal/businesses/{business}` with a portal token. Cashiers cannot
manage inventory. All routes below start with `/inventory/{outlet}`.

| Method | Suffix | Operation |
| --- | --- | --- |
| GET | (none) | Products, ingredients and recipes keyed by product ID |
| POST | /ingredients | Create with name, unit (g, ml, pcs), quantity and minimum |
| GET | /{id} | Latest stock movements for an ingredient or product |
| POST | /{id} | Adjust with kind (opening, in, out, count), quantity, minimum, revision and note |
| POST | /{product}/recipe | Replace recipe with revision and parts mapping ingredient IDs to positive integer amounts |

Stock and recipe revisions are independent. Use revision 0 on first setup.
On HTTP 409 with `stock_changed`, reload and review before resubmitting.
An insufficient balance returns `insufficient_stock`. Register menu responses
include optional `sellable`, limited by the finished balance and each recipe
ingredient. The server checks all lines together under database locks.
