# BarraPOS: user journeys and layout — research and proposal

Date: 2026-12-19. Status: for review before more Pro screens are built.

## 1. What we looked at

- Indonesian POS apps: Moka (GoTo), majoo, Pawoon, Qasir, Kasir Pintar, Mekari POS, Accurate POS.
- QRIS soundbox and merchant apps: GoPay Merchant (with GoPay Spiker), DANA soundbox, Telkomsel soundbox.
- Global references: Square POS / Square for Restaurants, Loyverse, Shopify POS.
- Mobile checkout guidance: Nielsen Norman Group, Stripe, Shopify.

Most Indonesian sources are vendor blogs and comparison articles, so feature and price claims are indicative. Square and Loyverse help centers are first-party documentation.

## 2. Findings

### 2.1 Staff sign-in on a shared counter device

- **Square:** the device is signed in once with the business account. Each team member then signs in with a personal 4-digit passcode that carries their permissions. The POS can ask for the passcode again after each sale or after a time-out. A shared "team passcode" exists but does not track who sold.
- **Loyverse:** staff get into the POS with a PIN or password. Employee management is a paid add-on.
- **majoo:** the owner adds an employee with name, access rights, outlet, email and PIN. Cashiers log in by choosing their name and entering the PIN.
- **Moka, Accurate:** employee management with a PIN per employee, plus shifts.

**Takeaway:** the industry pattern is two layers. The device is set up once by someone with an account. After that, people switch quickly with a personal PIN, often after every sale or shift change.

Our current model has cashiers type email and password on the phone, which is slower at a busy counter. The unified-account and role model still holds; the gap is the speed of switching on a phone that is already set up.

### 2.2 Device and layout

- Tablets are increasingly used as the cashier device by Indonesian small businesses. A 10-inch Android tablet costs about Rp 1–2.5 million.
- Moka is known for its tablet layout. Square uses side-by-side item details and the bill on larger screens, and a focused full-screen view on phones.
- Square keeps an always-visible bottom navigation and lets sellers choose which sections appear in it.
- Square and Loyverse let the merchant arrange the item grid. Loyverse offers custom pages (favourites), and Square offers shortcut tiles such as custom amount, discount and clear cart.
- Pawoon is noted for the shortest transaction flow.

**Takeaway:** the Pro POS should support tablet landscape as a first-class layout: menu on the left, the bill always visible on the right, and navigation as a side rail. Phone portrait stays single column with a cart bar, as built.

### 2.3 F&B order flow

- Moka has open bills and saved bills: the cashier creates a temporary bill and reopens it later. Loyverse has open tickets that can be sorted, reassigned and protected from voiding. Mekari POS supports merging and splitting bills.
- Pawoon supports split payment, where several methods pay one transaction.

**Takeaway:** small F&B outlets have two modes.
- **Pay first (quick service):** this is what we built.
- **Eat first, pay later (dine-in):** this needs an open bill per table that can be added to and paid at the end.

Today our orders can be left unpaid, but there is no deliberate "Simpan ke meja / tambah pesanan" flow.

### 2.4 Soundbox and QRIS trust

- Fake transfer screenshots, and staff swapping the QR for their own, are the main QRIS fraud patterns. One example was a gelato shop cashier who showed their personal QRIS.
- Bank Indonesia and the media advise waiting for the official payment notification before handing over goods.
- Soundboxes (GoPay Spiker, DANA, Telkomsel) solve this by speaking the amount. GoPay Merchant lets a merchant register for QRIS from the phone in a few minutes and shows transactions live.

**Takeaway:** our soundbox value (announce, never trust screenshots, sticker QR registered by us) is right. The weak spot is first-run setup: today it needs the web portal, while competitors do it on the phone.

### 2.5 Checkout screen guidance (general mobile)

- Keep the order summary visible.
- Use one column on phones, with large tap targets of at least 44 px and the main action at the bottom within thumb reach.
- Show only what is needed to finish.
- Always offer an easy way back to edit.

## 3. Proposed journeys

### A. Owner first run (on the phone, about 5 minutes)

1. Install the app, then tap **Daftar** (email and password).
2. Enter the business name and first outlet name (time zone is detected).
3. Choose **Basic** (soundbox) or **Coba Pro 30 hari**.
4. **HP ini siap:** the device check runs, the soundbox starts, and the screen shows "QRIS sedang disiapkan tim BarraPOS".
5. Optional: **Tambah kasir** (name and PIN). Email is only needed if they will log in on another phone.

The portal stays for bigger screens: reports, menu editing, multi-outlet, Tim.

### B. Shift at a set-up phone

1. **Siapa yang bertugas?** Pick your name, then enter your PIN.
2. Buka shift (opening cash).
3. Sell.
4. **Ganti kasir** (PIN) or **Tutup shift**.
5. Email and password are only for a phone that is not set up yet, and for the portal.

### C. Basic sale

- **Sticker QRIS:** the customer pays and the phone announces it. The cashier does nothing.
- **Amount QRIS:** keypad, then QR, then announcement.
- **Cash:** keypad, then Tunai.

### D. Pro sale: pay first (quick service)

- Menu (favourites first), then cart, then Bayar (QRIS or cash), then receipt (auto-print), then the next order.
- A **Nominal bebas** tile keeps the Basic speed for items not on the menu.

### E. Pro sale: eat first, pay later (dine-in)

1. Menu, then cart, then **Simpan ke Meja 4**.
2. The kitchen ticket prints, or appears on the kitchen screen later.
3. Later, open Pesanan → Meja 4 → **Tambah** (more items) or **Bayar** (split later).

### F. Owner check-in

- Ringkasan (sales today, QRIS vs cash, silent phones), available in the app for owner and manager roles, and in the portal.

## 4. Proposed layout

| Device | Basic | Pro |
|---|---|---|
| Phone, portrait | Keypad (as built) | Menu grid → cart bar → checkout (as built); tabs Kasir, Pesanan, Transaksi, Shift, Lainnya |
| Tablet, landscape | Keypad left, today's payments right | Menu left, bill right (always visible); side rail navigation; tap a table or open bill on the right |

Other layout changes:
- **Lainnya instead of Pengaturan:** it groups settings, the printer, the device check, Ganti kasir and Tutup shift, keeping the bottom bar to the daily essentials.
- **Owner and manager in the app:** an extra **Ringkasan** tab, shown by role.
- **Pro grid:** a **Favorit** page and a **Nominal bebas** tile.

## 5. Decisions needed

1. **Quick PIN switch on a set-up phone, on top of email and password.**
   - The account stays one per person with a role.
   - The PIN is only valid on phones already set up for that outlet.
2. **Owner first run in the app**, or keep setup in the web portal only.
3. **Tablet landscape support for Pro now**, or phone first and tablet later.
4. **Open bills for dine-in (Simpan ke meja)** before the kitchen screen and table QR.
5. **Owner Ringkasan inside the app**, by role.

## Sources

- [Square: require passcodes at point of sale](https://squareup.com/help/us/en/article/8357-require-passcodes-at-point-of-sale)
- [Square for Restaurants mobile POS](https://squareup.com/help/us/en/article/8152-take-orders-tableside-with-square-for-restaurants-mobile-pos)
- [Square: improvements to Square for Restaurants](https://squareup.com/help/article/8179-understand-improvements-to-square-for-restaurants)
- [Loyverse: employee management](https://loyverse.com:443/employee-management)
- [Loyverse: open tickets](https://help.loyverse.com/help/open-tickets)
- [Loyverse: arrange the sale screen](https://help.loyverse.com/help/how-arrange-sale-screen-loyverse)
- [majoo user guide (employees, PIN)](https://majoo.id/panduan-pengguna/detail/333)
- [Accurate POS: employee management](https://accurate.id/pos/fitur/management-karyawan/)
- [Mekari POS F&B: merge and split bills](https://help-center.mekari.com/hc/en-us/articles/57479223602329)
- [HashMicro: Moka POS review 2026](https://www.hashmicro.com/id/blog/review-aplikasi-moka-pos/)
- [Dealls: 12 aplikasi kasir terbaik](https://dealls.com/pengembangan-karir/aplikasi-kasir-terbaik)
- [VIVA: tablet Android murah untuk kasir UMKM](https://techno.viva.co.id/lifestyle/26192-tablet-android-murah-yang-banyak-dipakai-umkm-untuk-kasir-digital?page=all)
- [Bank Indonesia: memastikan pembayaran QRIS benar-benar masuk](https://www.bi.go.id/id/publikasi/ruang-media/cerita-bi/Pages/cara-memastikan-pembayaran-qris-benar-benar-masuk.aspx)
- [detik: QRIS bodong, modus pedagang dan konsumen](https://finance.detik.com/moneter/d-8116867/hati-hati-qris-bodong-bi-ungkap-modus-pedagang-dan-konsumen-nakal)
- [detik: cara kerja QRIS soundbox](https://inet.detik.com/business/d-8207135/cara-kerja-qris-soundbox-lindungi-pedagang-dari-bukti-transfer-palsu/amp)
- [GoPay: aplikasi GoPay Merchant](https://gopay.co.id/blog/serba-serbi-aplikasi-gopay-merchant-dan-keuntungannya)
- [Jawapos: daftar QRIS lewat GoPay Merchant](https://www.jawapos.com/ekonomi/2607300412/cara-daftar-qris-online-lewat-gopay-merchant-agar-bisnis-cepat-terhubung)
- [Nielsen Norman Group: mobile checkout UX](https://www.nngroup.com/articles/mobile-checkout-ux/)
- [Stripe: mobile checkout UI best practices](https://stripe.com/resources/more/checkout-screen-best-practices)
