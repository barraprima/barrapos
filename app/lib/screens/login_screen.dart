import 'package:flutter/material.dart';

import '../core/api.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Cashier login: email and password set by the owner in the portal. The
/// phone sets itself up for the cashier's outlet; no pairing code needed.
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key, required this.session});
  final Session session;
  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final email = TextEditingController();
  final password = TextEditingController();
  bool busy = false, hide = true;

  Future<void> submit({String? outletId}) async {
    if (email.text.trim().isEmpty || password.text.isEmpty) return;
    FocusScope.of(context).unfocus();
    setState(() => busy = true);
    try {
      await widget.session.login(email.text, password.text, outletId: outletId);
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    } on ApiError catch (e) {
      if (e.code == 'choose_outlet' && mounted) {
        final picked = await pickOutlet((e.details['outlets'] as List? ?? []).cast<Map>());
        if (picked != null) return submit(outletId: picked);
      } else if (mounted) {
        showError(context, e);
      }
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<String?> pickOutlet(List<Map> outlets) => showModalBottomSheet<String>(
    context: context,
    backgroundColor: context.palette.surface,
    builder: (c) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text('Pilih outlet', style: T.title),
          ),
          Padding(
            padding: EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text('HP ini akan dipasang di outlet yang Anda pilih.', style: context.caption),
          ),
          for (final o in outlets)
            ListTile(
              leading: const Icon(Icons.storefront_outlined),
              title: Text('${o['name']}', style: T.strong),
              onTap: () => Navigator.pop(c, '${o['id']}'),
            ),
          const SizedBox(height: 8),
        ],
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final setUp = s.stage == Stage.signedOut && s.outletLabel.isNotEmpty;
    return Scaffold(
      appBar: AppBar(),
      body: SafeArea(
        child: AutofillGroup(
          child: ListView(
            padding: const EdgeInsets.all(24),
            children: [
              const Text('Masuk', style: T.amountL),
              const SizedBox(height: 8),
              Text(
                setUp
                    ? 'HP ini terpasang di ${s.outletLabel}. Masuk dengan email bila lupa PIN atau belum punya PIN.'
                    : 'Pakai email dan password akun Anda. Akun kasir dibuat oleh pemilik usaha.',
                style: TextStyle(fontSize: 16, color: context.palette.muted, height: 1.4),
              ),
              const SizedBox(height: 28),
              const Text('Email', style: T.strong),
              const SizedBox(height: 8),
              TextField(
                controller: email,
                keyboardType: TextInputType.emailAddress,
                autocorrect: false,
                autofillHints: const [AutofillHints.email],
                textInputAction: TextInputAction.next,
                decoration: const InputDecoration(hintText: 'nama@contoh.com'),
              ),
              const SizedBox(height: 16),
              const Text('Password', style: T.strong),
              const SizedBox(height: 8),
              TextField(
                controller: password,
                obscureText: hide,
                autofillHints: const [AutofillHints.password],
                textInputAction: TextInputAction.done,
                onSubmitted: (_) => submit(),
                decoration: InputDecoration(
                  suffixIcon: IconButton(
                    icon: Icon(hide ? Icons.visibility_outlined : Icons.visibility_off_outlined),
                    onPressed: () => setState(() => hide = !hide),
                  ),
                ),
              ),
              const SizedBox(height: 28),
              PrimaryButton(label: 'Masuk', busy: busy, onPressed: submit),
              const SizedBox(height: 16),
              Text(
                'Lupa password? Minta pemilik atau manajer outlet menggantinya di portal.',
                textAlign: TextAlign.center,
                style: context.caption,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
