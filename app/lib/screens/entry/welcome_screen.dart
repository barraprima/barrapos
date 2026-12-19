import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../login_screen.dart';
import '../pair_screen.dart';
import 'owner_signup_screen.dart';

/// A new phone: "Saya pemilik usaha" or "Saya sudah punya akun".
class WelcomeScreen extends StatelessWidget {
  const WelcomeScreen({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) {
    void go(Widget w) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => w));
    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(24, 24, 24, 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const SizedBox(height: 24),
              const BrandMark(),
              const Spacer(),
              const Text('Kasir dan soundbox QRIS di HP Anda.', style: T.amountL),
              const SizedBox(height: 12),
              const Text(
                'Setiap pembayaran QRIS diumumkan dengan suara. Catat tunai, pesanan dan kas dalam satu aplikasi.',
                style: TextStyle(fontSize: 16, color: C.ink2, height: 1.45),
              ),
              const Spacer(),
              PrimaryButton(label: 'Saya pemilik usaha', onPressed: () => go(OwnerSignupScreen(session: session))),
              const SizedBox(height: 12),
              OutlineBtn(label: 'Saya sudah punya akun', onPressed: () => go(LoginScreen(session: session))),
              const SizedBox(height: 16),
              const Text(
                'Kasir tidak mendaftar sendiri. Akun kasir dibuat oleh pemilik atau manajer outlet.',
                textAlign: TextAlign.center,
                style: T.caption,
              ),
              TextButton(
                onPressed: () => go(PairScreen(session: session)),
                child: const Text('Pasang layar dapur dengan kode'),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The BarraPOS mark: an ink tile with the orange sound wave.
class BrandMark extends StatelessWidget {
  const BrandMark({super.key, this.size = 56});
  final double size;
  @override
  Widget build(BuildContext context) => Row(
    children: [
      Container(
        width: size,
        height: size,
        decoration: BoxDecoration(color: C.ink, borderRadius: BorderRadius.circular(size * .28)),
        child: Icon(Icons.graphic_eq_rounded, color: C.accent, size: size * .58),
      ),
      const SizedBox(width: 12),
      const Text('BarraPOS', style: TextStyle(fontFamily: display, fontSize: 24, fontWeight: FontWeight.w800)),
    ],
  );
}
