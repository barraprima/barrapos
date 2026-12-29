import 'package:flutter/material.dart';

import '../../core/api.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// J1 owner first run: Daftar, Usaha, Paket. PIN and "Tambah kasir"
/// follow on the next screens.
class OwnerSignupScreen extends StatefulWidget {
  const OwnerSignupScreen({super.key, required this.session});
  final Session session;
  @override
  State<OwnerSignupScreen> createState() => _OwnerSignupScreenState();
}

class _OwnerSignupScreenState extends State<OwnerSignupScreen> {
  int step = 0;
  final name = TextEditingController();
  final email = TextEditingController();
  final password = TextEditingController();
  final business = TextEditingController();
  final outlet = TextEditingController();
  bool tryPro = true, busy = false, hide = true;

  bool get canNext => switch (step) {
    0 => name.text.trim().isNotEmpty && email.text.contains('@') && password.text.length >= 8,
    1 => business.text.trim().isNotEmpty && outlet.text.trim().isNotEmpty,
    _ => true,
  };

  Future<void> next() async {
    FocusScope.of(context).unfocus();
    if (step < 2) return setState(() => step++);
    setState(() => busy = true);
    try {
      await widget.session.signUpOwner(
        name: name.text.trim(),
        email: email.text.trim(),
        password: password.text,
        business: business.text.trim(),
        outlet: outlet.text.trim(),
        tryPro: tryPro,
      );
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    } on ApiError catch (e) {
      if (!mounted) return;
      if (e.code == 'email_taken') {
        setState(() => step = 0);
        showError(context, ApiError(409, 'email_taken', 'Email ini sudah terdaftar. Pakai "Saya sudah punya akun".'));
      } else {
        showError(context, e);
      }
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Widget field(String label, TextEditingController c, {String? hint, TextInputType? type, bool secret = false, List<String>? autofill}) =>
      Padding(
        padding: const EdgeInsets.only(bottom: 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: T.strong),
            const SizedBox(height: 8),
            TextField(
              controller: c,
              keyboardType: type,
              obscureText: secret && hide,
              autocorrect: false,
              autofillHints: autofill,
              onChanged: (_) => setState(() {}),
              decoration: InputDecoration(
                hintText: hint,
                suffixIcon: secret
                    ? IconButton(
                        icon: Icon(hide ? Icons.visibility_outlined : Icons.visibility_off_outlined),
                        onPressed: () => setState(() => hide = !hide),
                      )
                    : null,
              ),
            ),
          ],
        ),
      );

  Widget plan(bool pro, String title, String price, String detail) {
    final on = tryPro == pro;
    return GestureDetector(
      onTap: () => setState(() => tryPro = pro),
      child: Container(
        margin: const EdgeInsets.only(bottom: 12),
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: on ? context.accentSoft : context.palette.surface,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: on ? context.accent : context.palette.line, width: on ? 2 : 1),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(on ? Icons.radio_button_checked : Icons.radio_button_off, color: on ? context.accent : context.palette.faint),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(child: Text(title, style: T.heading)),
                      Text(price, style: T.strong),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Text(detail, style: context.caption),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final titles = ['Daftar', 'Usaha Anda', 'Pilih paket'];
    return PopScope(
      canPop: step == 0 && !busy,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && !busy) setState(() => step--);
      },
      child: Scaffold(
        appBar: AppBar(title: Text('Langkah ${step + 1} dari 4')),
        body: SafeArea(
          child: Column(
            children: [
              LinearProgressIndicator(
                value: (step + 1) / 4,
                backgroundColor: context.palette.field,
                color: context.accent,
                minHeight: 3,
              ),
              Expanded(
                child: AutofillGroup(
                  child: ListView(
                    padding: const EdgeInsets.all(24),
                    children: [
                      Text(titles[step], style: T.amountL),
                      const SizedBox(height: 24),
                      if (step == 0) ...[
                        field('Nama Anda', name, hint: 'Sari Wulandari', autofill: [AutofillHints.name]),
                        field('Email', email, hint: 'nama@contoh.com', type: TextInputType.emailAddress, autofill: [AutofillHints.email]),
                        field('Password', password, hint: 'Minimal 8 karakter', secret: true, autofill: [AutofillHints.newPassword]),
                        Text('Email dan password dipakai untuk portal dan untuk memasang HP baru.', style: context.caption),
                      ],
                      if (step == 1) ...[
                        field('Nama usaha', business, hint: 'Kopi Senja'),
                        field('Nama outlet pertama', outlet, hint: 'Tebet'),
                        Text('Outlet lain bisa ditambah nanti di portal.', style: context.caption),
                      ],
                      if (step == 2) ...[
                        plan(false, 'Basic', 'Soundbox', 'Pengumuman QRIS, catat tunai, shift dan kas.'),
                        plan(true, 'Coba Pro 30 hari', 'Gratis', 'Menu, pesanan per meja, struk, pajak dan service.'),
                        const SizedBox(height: 4),
                        Text(
                          'QRIS untuk usaha Anda disiapkan oleh tim BarraPOS. Sambil menunggu, Anda sudah bisa mencatat penjualan tunai.',
                          style: context.caption,
                        ),
                      ],
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(24, 0, 24, 16),
                child: SizedBox(
                  width: double.infinity,
                  child: PrimaryButton(
                    label: step < 2 ? 'Lanjut' : 'Buat usaha',
                    busy: busy,
                    onPressed: canNext ? next : null,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
