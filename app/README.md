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

To pair: create a pairing code in the owner portal (or
`POST /v1/portal/businesses/{id}/outlets/{id}/pairing-codes`) and type it
on the first screen.

Known gaps: app icon, FCM wake-up, printer (Pro), offline cash queue.

## Android release bundle

Configure the ignored `android/key.properties` file with `storeFile` (absolute path or relative to `android/`), `storePassword`, `keyAlias` and `keyPassword`. Keep the upload key and credentials in a secure backup. Use the registered upload key for an existing Play app.

Run `fvm flutter build appbundle --release --dart-define=API_BASE=https://api.barraprima.com` for the current staging endpoint. Before publishing, confirm the API host and check the version in `pubspec.yaml`. The output is `build/app/outputs/bundle/release/app-release.aab`.
