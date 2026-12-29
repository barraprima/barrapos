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
              Text(
                'Setiap pembayaran QRIS diumumkan dengan suara. Catat tunai, pesanan dan kas dalam satu aplikasi.',
                style: TextStyle(fontSize: 16, color: context.palette.muted, height: 1.45),
              ),
              const Spacer(),
              PrimaryButton(label: 'Saya pemilik usaha', onPressed: () => go(OwnerSignupScreen(session: session))),
              const SizedBox(height: 12),
              OutlineBtn(label: 'Saya sudah punya akun', onPressed: () => go(LoginScreen(session: session))),
              const SizedBox(height: 16),
              Text(
                'Kasir tidak mendaftar sendiri. Akun kasir dibuat oleh pemilik atau manajer outlet.',
                textAlign: TextAlign.center,
                style: context.caption,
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

/// The BarraPOS mark and name.
class BrandMark extends StatelessWidget {
  const BrandMark({super.key, this.size = 56});
  final double size;
  @override
  Widget build(BuildContext context) => Row(
    children: [
      Image.asset('assets/brand/mark.png', height: size, filterQuality: FilterQuality.medium),
      const SizedBox(width: 12),
      Text.rich(
        TextSpan(
          children: [
            TextSpan(text: 'Barra', style: TextStyle(color: context.palette.ink)),
            const TextSpan(text: 'POS', style: TextStyle(color: Color(0xFF05B3D8))),
          ],
        ),
        style: const TextStyle(fontFamily: display, fontSize: 26, fontWeight: FontWeight.w800),
      ),
    ],
  );
}
