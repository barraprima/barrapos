# BarraPOS design system (v2)

Date: 2026-12-19. This replaces `data-dashboard.md`, a generic data-dashboard template that did not fit a counter app.

BarraPOS is used standing at a counter, with one hand, in a noisy room, by people who are not "app people". It must feel calm, warm and certain. Its look follows the Barraprima brand (barraprima-web): warm paper, ink, and one orange accent.

## 1. Principles

1. **The amount is the hero.** Every money screen leads with one large number. Everything else is secondary.
2. **One obvious next step.** Each screen has one primary action, bottom-right on tablet and full-width at the bottom on phone.
3. **Calm until it matters.** Neutral surfaces. Colour is reserved for money states: paid (green), waiting (orange), problem (red).
4. **Fewer taps than paper.** Every frequent action is one tap from Kasir: quick sale, cash, petty cash, switching cashier.
5. **Trust the sound, not the screenshot.** Payment confirmation is loud, large and unmistakable, and impossible to fake with a customer's phone.
6. **Bahasa sehari-hari.** Short verbs: Bayar, Simpan, Tambah, Kirim. No jargon such as "settlement" or "void".

## 2. Colour

| Token | Hex | Use |
|---|---|---|
| `paper` | `#FAF8F5` | App background |
| `surface` | `#FFFFFF` | Cards, sheets, bill panel |
| `surface-2` | `#F3EFEA` | Inputs, keypad keys, quiet chips |
| `ink` | `#17181C` | Text, primary icons, dark surfaces |
| `ink-2` | `#57534E` | Secondary text |
| `ink-3` | `#A8A29E` | Placeholders, disabled |
| `line` | `#E7E2DC` | Hairline borders, dividers |
| `accent` | `#FF6100` | Primary buttons, selection, the active tab |
| `accent-deep` | `#C2410C` | Accent text on light backgrounds |
| `accent-soft` | `#FFF1E8` | Selected tiles, highlights |
| `paid` | `#15803D` | Paid (Lunas), success |
| `paid-soft` | `#EAF6EE` | Paid backgrounds |
| `wait` | `#B45309` | Waiting, needs attention |
| `wait-soft` | `#FFF7E6` | Warning backgrounds |
| `problem` | `#B42318` | Error, cash difference, refused |
| `problem-soft` | `#FDECEA` | Error backgrounds |

Rules:
- Only one accent element per screen: the primary action, or the active selection.
- The **Lunas** moment uses a full `paid` surface with white text. It is the only full-colour screen in the app.
- Dark `ink` surfaces are used for the cart bar and the tablet side rail, which anchor the layout.
- Contrast: body text at least 4.5:1; amounts use `ink` on `surface` or `paper`.

## 3. Type

| Role | Font | Size / weight | Notes |
|---|---|---|---|
| Amount XL | Schibsted Grotesk | 44 / 800 | QR and Lunas screens; tabular figures |
| Amount L | Schibsted Grotesk | 32 / 800 | Keypad, totals |
| Title | Schibsted Grotesk | 22 / 700 | Screen titles |
| Heading | Schibsted Grotesk | 17 / 700 | Card and section headings |
| Body | IBM Plex Sans | 15 / 400 | All text |
| Body strong | IBM Plex Sans | 15 / 600 | Item names, row titles |
| Caption | IBM Plex Sans | 13 / 500 | Meta: time, method, cashier |
| Label | IBM Plex Sans | 12 / 600, +0.06em, caps | Section labels |
| Receipt | IBM Plex Mono | 13 / 400 | Receipts, codes |

- Rupiah: "Rp" is set at 60 % size and medium weight before large amounts (for example, the "Rp" in **Rp 78.540**). Use dots for thousands and no decimals.
- Use tabular figures (`font-feature-settings: "tnum"`) wherever numbers line up in columns.

## 4. Space, shape, depth

- Spacing uses a 4 pt base: 4, 8, 12, 16, 20, 24, 32, 40. The page margin is 16 on phone and 24 on tablet.
- Radius: 14 for cards and sheets, 12 for buttons, inputs and keys, and 999 for chips and pills.
- Borders are 1 px `line`. Shadows appear only on floating elements (sheets, the cart bar): `0 8px 24px rgba(23,24,28,.10)`.
- Touch targets are at least 48 dp. Keypad keys are 64 dp tall on phone and 72 dp on tablet.

## 5. Layout

**Phone (portrait, 360–430 wide)**
- Header with outlet, person avatar and sound status; content; bottom tab bar.
- Tabs for every role: **Home · Pesanan · Kasir · Shift · Lainnya**. **Kasir** is a floating orange button in the centre of the bar.
- Basic outlets show **Transaksi** in the Pesanan slot.
- **Home:** today's sales (the shift for cashiers, the outlet for owners and managers), quick actions (Kasir, Kas keluar, Ganti kasir, Produk), the drawer, open bills and the latest payments. Owners and managers also see the last 7 days.
- **Lainnya → Produk** (owners and managers, Pro): add and edit items, categories, prices, options, outlet price and stock. **Lainnya → Meja** edits the table list.

**Tablet (landscape, 1024–1366 wide)**
- A side rail (88 wide, `ink`) with the same sections.
- A content area split about 62/38: menu grid or table map on the left, the **bill panel** on the right, always visible.
- Sheets become centred dialogs of up to 560 wide.

**Customer web menu (phone)**
- Single column, with a sticky category bar and a sticky cart bar. No login.

## 6. Components

| Component | Spec |
|---|---|
| **Primary button** | `accent` fill, white 17/700 label, 56 tall, radius 12. One per screen. |
| **Secondary button** | `surface` with a `line` border, `ink` label. |
| **Quiet button** | Text only, `accent-deep`. |
| **Keypad** | 3×4 keys on `surface-2`, no borders, 26/600 digits, with "000" and ⌫ keys. Haptic feedback on press. |
| **Amount display** | A label, then "Rp" small with the large amount, and a hint line below (change, minimum). |
| **Item tile** | 2 columns on phone, 4–5 on tablet. White, a `line` border, name 15/600 on up to 2 lines, price 13 `ink-2`. Selected: `accent` border plus a quantity badge. Sold out: faded with a "Habis" pill. Menu items only. |
| **Mode switch** | A segmented control at the top of Kasir (Pro): **Menu \| Nominal**. Nominal is the Basic keypad (fast charge). It remembers the last mode per phone. |
| **Bill panel** | Lines (qty × name, options in a caption, amount right-aligned), then subtotal, discount, service, PB1, then a **Total** row in Amount L, then the primary button. |
| **Cart bar** (phone) | An `ink` bar 64 tall floating above the tabs: "3 item · Rp 68.000" and **Lanjut →**. |
| **Status pill** | Lunas (`paid-soft`/`paid`), Menunggu (`wait-soft`/`wait`), Batal (`surface-2`/`ink-2`), Ditolak (`problem-soft`/`problem`). |
| **Table card** | Name, then the state (Kosong / Terisi · Rp / Pesan dari QR); a "Baru" dot for new QR orders. |
| **Person chip** | Initials avatar on `accent-soft` with `accent-deep` text, and the name. |
| **Sheet** | `surface`, radius 14 at the top, a grabber, a title in Heading, the primary action at the bottom. |
| **Toast** | `ink` background, white text, 3 s, at the bottom. |

## 7. Sound, haptics, motion

- **Payment:** a chime, then the voice "Pembayaran diterima, …", a green full-screen Lunas for 4 s, then back to the screen before.
- **New table order:** a two-tone chime, then the voice "Pesanan baru, Meja 4", and a badge on the Pesanan tab.
- **Haptics:** light on keypad keys, success on Lunas, error on a wrong PIN.
- **Motion:** 200 ms ease-out for sheets and tab changes; nothing decorative.

## 8. Copy

- Use "Anda" in owner screens and a neutral tone with cashiers. Write numbers as "Rp 25.000".
- Name buttons by their result: **Simpan ke meja**, **Tampilkan QRIS**, **Terima tunai**, **Tutup shift**.
- Errors say what to do next: "PIN salah. Sisa 3 kali coba."
- Never mention payment providers: say "QRIS", never the aggregator.
