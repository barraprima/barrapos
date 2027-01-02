# Scan to Order

## Outlet setup

Apply backend migrations through 0020 and deploy the API, the portal export including /order/, and the cashier app together. The API must allow requests from the portal origin. Use HTTPS. Confirm the public portal address works from a customer's phone before printing table codes.

An owner or administrator selects a Pro outlet (including a live trial), opens **Outlet → Atur meja**, saves the labels and selects **Aktifkan QR** for each participating table. Download the SVG for printing. Test the menu link and match the displayed outlet and table to the print location. Disabling a code or deleting a table expires its pending requests. Re-enabling generates a different code. Replace old prints.

## During service

Keep a signed-in cashier app open with a shift running. **Pesanan → QR** refreshes every six seconds in the foreground. The customer scans the table code, adds menu items, edits options and quantities, enters a name and submits the cart. The server checks current prices and tax. The cart stays in memory until submission. After submission the browser tab keeps a private status key for reloads.

The first version accepts one outstanding request or unpaid bill per table. Add further items to the open bill at the cashier. Unaccepted requests expire after 30 minutes. The cashier can reject a request or accept it to create a bill, deduct inventory and send a kitchen ticket in one transaction. If the menu has changed, reject the stale request and ask the guest to reorder.

- **Bayar di kasir** opens the bill for settlement using the outlet's enabled methods.
- **QRIS** appears for eligible amounts when dynamic QRIS is enabled and ready. Cashier acceptance opens the existing payment screen. The guest page shows the same pending QRIS for the current balance. The guest can save the PNG and import it in a compatible payment app. If QRIS generation fails, settle the existing bill at the cashier. Only confirmed payments count.

The guest page polls for payment and the initial kitchen ticket status. It has no access to other orders. The table link is reusable. Keep it separate from the payment QRIS, which is generated for a specific bill. Guest ordering uses an opaque revocable table key in the URL fragment and public POST requests under /v1/scan. Status access ends after 24 hours. This release requires cashier acceptance for both payment paths.
