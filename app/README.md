# BarraPOS app (Android)

The outlet phone: payment soundbox plus a small cashier. Flutter for the
screens; a Kotlin foreground service for everything that must keep
working while the app is closed or the screen is off.

| Part | Where | What it does |
|---|---|---|
| Soundbox service | `android/.../SoundboxService.kt` | One WebSocket to `/v1/ws`; announces each payment (chime + Indonesian TTS), ACKs it, reconnects with backoff, sends a device health report every 5 min, starts on boot |
| Token store | `Store.kt` | Owns the device refresh and access tokens; Flutter asks for an access token over the method channel |
| Announcer | `Announcer.kt`, `Terbilang.kt` | "Pembayaran diterima, dua puluh lima ribu rupiah" on the media stream |
| Screens | `lib/screens/` | Pair, cashier PIN, open shift, Kasir, QRIS, Paid, Transaksi, Shift, Tutup shift, Pengaturan, Cek perangkat |

Flutter version is pinned in `.fvmrc` (3.41.5).

```sh
fvm flutter test                       # Dart unit tests
(cd android && ./gradlew :app:testDebugUnitTest)   # Kotlin unit tests
fvm flutter run                        # against https://api.barraprima.com (staging)
fvm flutter run --dart-define=API_BASE=http://10.0.2.2:8080   # local backend from the emulator
```

## Sign-in paths

- **Buka kasir** opens the register for a cashier or an owner working a shift.
  Email users select from a searchable list if they have multiple outlets.
- **Kelola usaha** opens outlet and cashier setup without starting a shift.
  **Daftar usaha baru** starts registration separately.
- For a PIN-only cashier, the owner opens **Kelola usaha → Outlet → Kode HP kasir**
  on a trusted device. Enter the single-use code on the new phone under
  **Buka kasir → Pakai kode dari pemilik**. Choose a name and enter a PIN.
- Returning users select their name on the shared register. Email fallback
  uses the paired outlet. To change outlets, unpair the phone first.
- **Pasang layar dapur** uses a kitchen code issued from **Lainnya**.

Known gaps: app icon, FCM wake-up, printer (Pro), offline cash queue.

## Android release bundle

Configure the ignored `android/key.properties` file with `storeFile` (absolute path or relative to `android/`), `storePassword`, `keyAlias` and `keyPassword`. Keep the upload key and credentials in a secure backup. Use the registered upload key for an existing Play app.

Run `fvm flutter build appbundle --release --dart-define=API_BASE=https://api.barraprima.com` for the current staging endpoint. Before publishing, confirm the API host and check the version in `pubspec.yaml`. The output is `build/app/outputs/bundle/release/app-release.aab`.

## Owner setup on Android

Choose **Kelola usaha** on the welcome or staff screen, the storefront
icon before opening a shift, or **Lainnya → Outlet & kasir** during a shift.
Use an owner or admin email and password. A paired phone manages only its
own business. An unpaired phone can select among eligible businesses.

Create an outlet with its local time zone and business-day cutoff, then use
**Tambah kasir di sini** to preselect that outlet. New outlets use the Basic
plan and central settlement. Edit the outlet to update its receipt address.
PIN cashiers need a configured phone. Email cashiers can set up a new
phone by signing in and selecting an assigned outlet. Reassignments end
active cashier sessions. Choose **Selesai** before handing back the device.

Owner setup uses the existing account endpoints. The app keeps the setup
token in memory and requests logout on exit. It does not re-pair the POS.
