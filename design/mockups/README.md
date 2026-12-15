# BarraPOS mockups

Mobile mockups (390 × 844) for the Basic and Pro packages. Screen copy is in Bahasa Indonesia.

Each `*.dc.html` file is one screen authored for the Claude design canvas. `canvas.json` holds the board layout. The files load `./support.js` from the canvas runtime, which is not included here, so they do not render as standalone pages.

## Cashier app (outlet phone, Android)

| Screen | File |
|---|---|
| Kasir: input nominal | [Main.dc.html](Main.dc.html) |
| Kasir: QRIS dinamis | [Qris.dc.html](Qris.dc.html) |
| Kasir: pembayaran diterima | [Paid.dc.html](Paid.dc.html) |
| Kasir: transaksi shift | [Feed.dc.html](Feed.dc.html) |
| Kasir: tutup shift | [Shift.dc.html](Shift.dc.html) |
| Kasir: pengaturan (Basic) | [SettingsBasic.dc.html](SettingsBasic.dc.html) |
| Kasir: pengaturan (Pro) | [Settings.dc.html](Settings.dc.html) |
| Kasir: cek perangkat | [Health.dc.html](Health.dc.html) |

## Owner portal (web, mobile-first)

| Screen | File |
|---|---|
| Pemilik: ringkasan | [Owner.dc.html](Owner.dc.html) |
| Pemilik: transaksi | [OwnerTx.dc.html](OwnerTx.dc.html) |
| Pemilik: pencairan | [Settlement.dc.html](Settlement.dc.html) |
| Pro · Pemilik: menu | [MenuEditor.dc.html](MenuEditor.dc.html) |

## Pro: cashier and kitchen

| Screen | File |
|---|---|
| Pro · Kasir: menu & keranjang | [ProCart.dc.html](ProCart.dc.html) |
| Pro · Kasir: checkout | [ProCheckout.dc.html](ProCheckout.dc.html) |
| Pro · Kasir: struk | [ProReceipt.dc.html](ProReceipt.dc.html) |
| Pro · Kasir: pesanan masuk | [ProOrders.dc.html](ProOrders.dc.html) |
| Pro · Dapur: tiket | [Kitchen.dc.html](Kitchen.dc.html) |
| Pro · Kasir: printer & cetak otomatis | [Printer.dc.html](Printer.dc.html) |

## Pro: customer table menu (web)

| Screen | File |
|---|---|
| Pro · Pelanggan: menu meja | [CustMenu.dc.html](CustMenu.dc.html) |
| Pro · Pelanggan: bayar | [CustPay.dc.html](CustPay.dc.html) |
| Pro · Pelanggan: status pesanan | [CustStatus.dc.html](CustStatus.dc.html) |
