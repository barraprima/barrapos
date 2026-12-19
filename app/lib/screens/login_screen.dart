import 'package:flutter/material.dart';

import '../core/api.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'pair_screen.dart';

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
    backgroundColor: Colors.white,
    builder: (c) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.fromLTRB(20, 20, 20, 8),
            child: Text('Kerja di outlet mana hari ini?', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
          ),
          for (final o in outlets)
            ListTile(
              leading: const Icon(Icons.storefront_outlined),
              title: Text('${o['name']}', style: const TextStyle(fontSize: 17)),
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
      body: SafeArea(
        child: AutofillGroup(
          child: ListView(
            padding: const EdgeInsets.all(24),
            children: [
              const SizedBox(height: 24),
              Align(
                alignment: Alignment.centerLeft,
                child: Container(
                  width: 64,
                  height: 64,
                  decoration: BoxDecoration(color: C.blueSoft, borderRadius: BorderRadius.circular(16)),
                  child: const Icon(Icons.volume_up_rounded, color: C.blue, size: 34),
                ),
              ),
              const SizedBox(height: 20),
              const Text('Masuk kasir', style: TextStyle(fontSize: 28, fontWeight: FontWeight.w800)),
              const SizedBox(height: 8),
              Text(
                setUp
                    ? 'HP ini terpasang di ${s.outletLabel} dan tetap mengumumkan pembayaran. Masuk untuk mulai shift.'
                    : 'Pakai email dan password dari pemilik usaha.',
                style: const TextStyle(fontSize: 16, color: C.muted, height: 1.4),
              ),
              const SizedBox(height: 28),
              const Text('Email', style: TextStyle(fontWeight: FontWeight.w600)),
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
              const Text('Password', style: TextStyle(fontWeight: FontWeight.w600)),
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
              const Text(
                'Lupa password? Minta pemilik atau manajer outlet menggantinya di portal.',
                textAlign: TextAlign.center,
                style: TextStyle(color: C.muted),
              ),
              if (!setUp) ...[
                const SizedBox(height: 24),
                TextButton(
                  onPressed: () =>
                      Navigator.of(context).push(MaterialPageRoute(builder: (_) => PairScreen(session: s))),
                  child: const Text('Pasang dengan kode dari portal'),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
