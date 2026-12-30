import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../login_screen.dart';
import '../pair_screen.dart';
import 'owner_signup_screen.dart';

/// Choose a task before entering credentials. Account permissions are
/// checked by the server, independently of the chosen task.
class WelcomeScreen extends StatelessWidget {
  const WelcomeScreen({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) {
    void go(Widget w) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => w));
    final colors = context.palette;
    Widget path({
      required String title,
      required String detail,
      required IconData icon,
      required VoidCallback open,
      bool primary = false,
    }) {
      final fg = primary ? Colors.white : colors.ink;
      return Material(
        color: colors.surface,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(20),
          side: primary ? BorderSide.none : BorderSide(color: colors.line),
        ),
        child: Ink(
          decoration: BoxDecoration(gradient: primary ? colors.gradient : null),
          child: InkWell(
            onTap: open,
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Container(
                        padding: const EdgeInsets.all(11),
                        decoration: BoxDecoration(
                          color: primary ? colors.main : context.accentSoft,
                          borderRadius: BorderRadius.circular(14),
                        ),
                        child: Icon(icon, color: primary ? Colors.white : context.accentDeep, size: 26),
                      ),
                      const Spacer(),
                      Icon(Icons.arrow_forward_rounded, color: fg),
                    ],
                  ),
                  const SizedBox(height: 18),
                  Text(title, style: T.title.copyWith(color: fg)),
                  const SizedBox(height: 5),
                  Text(
                    detail,
                    style: T.body.copyWith(color: primary ? Colors.white.withValues(alpha: .88) : colors.muted),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(22),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 760),
              child: LayoutBuilder(
                builder: (context, box) {
                  final wide = box.maxWidth >= 600;
                  final cashier = path(
                    title: 'Buka kasir',
                    detail: 'Masuk untuk melayani pelanggan atau pasang HP kasir dengan kode.',
                    icon: Icons.point_of_sale_outlined,
                    primary: true,
                    open: () => go(LoginScreen(session: session)),
                  );
                  final owner = path(
                    title: 'Kelola usaha',
                    detail: 'Masuk sebagai pemilik atau admin untuk mengatur outlet dan kasir.',
                    icon: Icons.storefront_outlined,
                    open: () => go(LoginScreen(session: session, ownerTools: true)),
                  );
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      const BrandMark(size: 44),
                      const SizedBox(height: 32),
                      Text('Selamat datang', style: T.amountL.copyWith(color: colors.ink)),
                      const SizedBox(height: 20),
                      if (wide)
                        IntrinsicHeight(
                          child: Row(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              Expanded(child: cashier),
                              const SizedBox(width: 16),
                              Expanded(child: owner),
                            ],
                          ),
                        )
                      else ...[
                        cashier,
                        const SizedBox(height: 12),
                        owner,
                      ],
                      const SizedBox(height: 18),
                      TextButton.icon(
                        onPressed: () => go(OwnerSignupScreen(session: session)),
                        icon: const Icon(Icons.add_business_outlined),
                        label: const Text('Daftar usaha baru'),
                      ),
                      Divider(color: colors.line),
                      TextButton.icon(
                        onPressed: () => go(PairScreen(session: session, kitchen: true)),
                        icon: const Icon(Icons.soup_kitchen_outlined, size: 19),
                        label: const Text('Pasang layar dapur'),
                      ),
                    ],
                  );
                },
              ),
            ),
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
            TextSpan(
              text: 'Barra',
              style: TextStyle(color: context.palette.ink),
            ),
            const TextSpan(
              text: 'POS',
              style: TextStyle(color: Color(0xFF05B3D8)),
            ),
          ],
        ),
        style: const TextStyle(fontFamily: display, fontSize: 26, fontWeight: FontWeight.w800),
      ),
    ],
  );
}
