# BarraPOS user journeys (v2)

Date: 2026-12-19. This replaces the screen flows implied by the v1 mockups. It follows the research in [RESEARCH_JOURNEY_LAYOUT.md](RESEARCH_JOURNEY_LAYOUT.md).

Decisions taken on 2026-12-19:
- **Accounts:** one account per person with a role per business. A personal **PIN** switches people on a phone that is already set up.
- **Phone setup:** the owner sets up the business **on the phone**; the portal is for big screens.
- **Layout:** Pro has a **tablet landscape** layout as well as the phone layout.
- **Dine-in:** **open bills** (eat first, pay later) per table.
- **Owner summary:** owners and managers get **Ringkasan** in the app.
- **New flows:** **kas kecil** (petty cash), **tambah pesanan** (add to an open bill), **tagih cepat** (fast charge) and **pesanan meja** (table QR ordering).

## Roles on the phone

| Role | POS (app) | Ringkasan tab | Portal |
|---|---|---|---|
| Kasir | Yes, at their outlets | No | No |
| Manajer outlet | Yes | Their outlets | Their outlets |
| Admin / Pemilik | Yes | All outlets | Everything |

## J0. Entry point (what the app shows when it opens)

The entry map is mockup `00-alur`.

| Phone state | First screen | Then |
|---|---|---|
| **New phone** (never set up) | **Buka aplikasi**: two choices, "Saya pemilik usaha" and "Saya sudah punya akun" | Owner: J1. Account: **Masuk** (email and password), then **Pilih outlet** if there are several, then **Buat PIN** if there is none yet, then the shift |
| **Set up for an outlet** | **Siapa yang bertugas?** (the lock screen) | Name, then PIN, then **Buka shift** if no shift is open on this phone, then **Kasir** |
| Signed in, not idle | The screen last used | Auto-lock (optional) returns to *Siapa yang bertugas?* |

Rules:
- There is no cashier self sign-up. Cashier accounts are created by the owner or a manager (Tim), and the welcome screen says so.
- Email and password are only for a new phone, a forgotten PIN, moving the phone to another outlet, and the portal.
- A set-up phone always announces payments, even on the lock screen.

## J1. Owner first run (about 5 minutes)

1. **Install BarraPOS → Daftar:** name, email, password.
2. **Usaha:** business name and first outlet name; time zone is detected.
3. **Paket:** Basic (soundbox) or **Coba Pro 30 hari**.
4. **PIN:** the owner sets a 4–6 digit PIN for quick switching on this phone.
5. **HP siap:** the device check runs (volume, battery, notifications) and the soundbox starts. The screen says "QRIS sedang disiapkan tim BarraPOS". Until QRIS is active the owner can still record cash sales.
6. **Optional, Tambah kasir:** name, then a PIN set by the owner; an email is optional and only needed for that person to log in on another phone. This can also be done later in Lainnya → Tim, or in the portal.

**Done when:** the phone shows the Kasir screen with "Suara aktif".

## J2. Start of day and switching people (PIN)

1. The phone is already set up for the outlet, so the app opens on **Siapa yang bertugas?**: the faces and names of everyone with POS access at this outlet.
2. Tap a name, enter the **PIN**, and you're in. Five wrong PINs lock PIN entry on this phone for 5 minutes.
3. **Buka shift:** opening cash. If a shift is already open on this phone, continue it (one shift per phone).
4. **Ganti kasir:** tap the avatar in the header, then the name list and PIN. The shift stays open.
5. **Kunci otomatis:** optional per outlet, after 5, 15 or 30 minutes idle, or after every sale.
6. **Email and password** are only needed on a phone that isn't set up, and when a PIN is forgotten. The owner can reset a PIN.

The soundbox keeps announcing on the lock screen and while nobody is signed in.

## J3. Basic sale

- **QRIS stiker:** the customer pays and the phone announces "Pembayaran diterima, …". The cashier does nothing.
- **QRIS nominal:** keypad, then **QRIS**. The QR shows with a countdown, and on payment the phone announces it and shows Lunas.
- **Tunai:** keypad, then **Tunai**, then quick amounts and the change.

## J4. Pro: fast charge (Kasir → Nominal)

Fast charge is a **mode of the Kasir screen**, not a menu item: a switch at the top of Kasir reads **Menu | Nominal**.
- **Nominal** is the same keypad as Basic: enter an amount and an optional note, then **QRIS** or **Tunai** directly, with no cart.
- The sale is stored as an order with one line "Nominal" (and the note), so receipts and reports stay consistent.
- **+ Masukkan ke pesanan** adds the amount as a line to the current cart instead, for example a custom item on a table's bill.
- The switch remembers the last mode used on each phone, so a counter that mostly charges amounts stays on Nominal.

## J5. Pro: pay first (quick service)

1. Menu (Kasir in **Menu** mode): Favorit first, then categories and search. Tap an item; a sheet opens if it has options.
2. Bill: on the right on a tablet, or behind the cart bar on a phone. Change quantities, notes, discount, and dine in or take away.
3. **Bayar:** QRIS, Tunai or **Split** (part QRIS, part cash).
4. **Lunas:** auto-print the receipt, or send it on WhatsApp, then start the next order.

## J6. Pro: eat first, pay later (open bill)

1. Build the order, then **Simpan ke meja** and pick a table (or a name for take-away). The kitchen ticket prints or goes to the kitchen screen.
2. The table shows as **Terisi · Rp 82.000** in **Meja / Pesanan**.
3. **Tambah pesanan:** open the table, tap **Tambah**, pick menu items, then **Kirim**. Only the new items go to the kitchen.
4. **Bayar:** open the table, then Bayar (or split bill by item or by amount), then the receipt. The table becomes empty.
5. **Pindah meja** and **Gabung meja**: from the table menu.
6. **Batal item:** before payment, with a reason. If the item has already been sent to the kitchen, a manager PIN is required.

## J7. Pro: table order (customer QR at the table)

1. The customer scans the **QR on the table** (printed from the portal, one per table) and opens the web menu, which needs no app.
2. They choose items and options, enter a name, and choose:
   - **Bayar sekarang (QRIS):** the order is paid and goes straight to the kitchen.
   - **Bayar di kasir:** the order waits for the cashier to accept it.
3. The cashier's phone chimes and says **"Pesanan baru, Meja 4"**, and the order appears in **Pesanan masuk**. The cashier taps **Terima** (it goes to the kitchen) or **Tolak** (with a reason).
4. The customer sees the status: *Diterima → Dimasak → Siap → Selesai*. More orders from the same table join the open bill.
5. Limits:
   - At most 3 unpaid orders per table.
   - Unaccepted orders cancel after 30 minutes.
   - Prices are always set by the server.

## J8. Petty cash (kas kecil)

Money in or out of the drawer that isn't a sale: buying ice, gas, change from the bank.

1. Go to **Shift → Kas kecil → Kas keluar** (or **Kas masuk**).
2. Enter the amount, a category (Belanja bahan, Operasional, Ambil untuk setor, Tambah modal, Lainnya), a note, and an optional photo of the receipt.
3. The entry joins the shift. **Seharusnya ada** = modal awal + penjualan tunai + kas masuk − kas keluar.
4. The shift close screen lists kas kecil separately. The owner sees it in the portal and in Ringkasan, with an alert above an amount the owner sets per outlet.

## J9. Close shift

1. **Shift → Tutup shift.**
2. The drawer summary shows modal awal, penjualan tunai, kas masuk, kas keluar and **Seharusnya ada**.
3. Count the cash. A difference needs a reason.
4. Review QRIS (paid, expired, cancelled) and open bills still unpaid. Closing is blocked while bills are open, unless a manager moves them to the next shift.
5. **Tutup shift:** the report prints if a printer is set, and the owner gets a push notification and sees it in the portal.

## J10. Owner check-in (Ringkasan in the app)

- **Ringkasan tab:** today, with QRIS, cash and petty cash, sales per hour and per outlet, silent phones, open bills, and the shifts with a cash difference.
- **Alerts** (push): a silent phone, a cash difference above the threshold, petty cash above the threshold, an item voided after the kitchen, and a shift closed.

## J11. Kitchen screen (Pro)

The kitchen screen is a **device mode**, not a person or a role. Kitchen staff do not sign in, handle money or see sales.

1. **Set up:** on the cashier phone, an owner or manager opens **Lainnya → Pasang layar dapur** and gets an 8-letter code. On the kitchen phone or tablet, open BarraPOS, tap **Pasang layar dapur dengan kode** and enter it. The device stays a kitchen screen until it is removed.
2. **Tickets:** every batch of an order is one ticket. A ticket arrives when:
   - an open bill is saved to a table (**Simpan ke meja**),
   - items are added to a bill (**Tambah → Kirim**), as a new ticket marked "Tambahan 2",
   - a pay-first order is paid.
   Lines with only an amount (Nominal) never go to the kitchen.
3. **Flow:** each ticket moves **Baru → Dimasak → Siap → Sudah diantar** with one tap. A long press undoes one step. New tickets chime.
4. **Timing:** each ticket shows minutes since it was sent: amber after 10 minutes and red after 20.
5. **Cashier side:** the bill shows each batch as Dikirim ke dapur, Dimasak, Siap diantar or Sudah diantar.
6. **No kitchen screen:** a printed kitchen ticket on the cashier printer comes later.

## Screen map (v2)

| Area | Phone | Tablet landscape (Pro) |
|---|---|---|
| Entry | Daftar/Masuk, Siapa yang bertugas + PIN, Buka shift | Same, centered |
| Kasir | Basic keypad; Pro menu grid + cart bar | Menu left, bill right, side rail |
| Pesanan | Open bills by table, incoming table orders | Table map, bill panel |
| Bayar | Sheet: QRIS / Tunai / Split | Pay panel replaces bill panel |
| Lunas | Full screen, auto-print, WhatsApp | Panel |
| Shift | Drawer, kas kecil, tutup shift | Same, two columns |
| Ringkasan | Owner and manager only | Dashboard grid |
| Lainnya | Tim, printer, device check, suara, paket, outlet | Same |
| Customer web | Menu, keranjang, bayar, status | n/a |
