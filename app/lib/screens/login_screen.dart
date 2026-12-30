import 'package:flutter/material.dart';

import 'owner_tools.dart';
import 'pair_screen.dart';
import '../core/api.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// POS login sets up the device. Owner setup uses an independent account
/// session so the register and current shift can stay in place.
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key, required this.session, this.ownerTools = false});
  final bool ownerTools;
  final Session session;
  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final email = TextEditingController();
  final password = TextEditingController();
  bool busy = false, hide = true;

  @override
  void dispose() {
    email.dispose();
    password.dispose();
    super.dispose();
  }

  Future<void> manage() async {
    if (busy) return;
    if (email.text.trim().isEmpty || password.text.isEmpty) {
      return showError(context, 'Isi email dan password pemilik.');
    }
    FocusScope.of(context).unfocus();
    setState(() => busy = true);
    Portal? account;
    try {
      final portal = await Portal.login(email.text, password.text);
      account = portal;
      if (!mounted) return;
      password.clear();
      setState(() => hide = true);
      final s = widget.session;
      final businesses = await ownerBusinesses(portal, s.me['business_id']);
      if (!mounted) return;
      if (businesses.isEmpty) return showError(context, 'Gunakan akun pemilik atau admin usaha ini.');
      await Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => OwnerTools(session: s, portal: portal, businesses: businesses),
        ),
      );
      if (mounted && widget.ownerTools) Navigator.pop(context);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      account?.logout();
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> submit() async {
    if (widget.ownerTools) return manage();
    if (busy) return;
    if (email.text.trim().isEmpty || password.text.isEmpty) {
      return showError(context, 'Isi email dan password.');
    }
    FocusScope.of(context).unfocus();
    setState(() => busy = true);
    final session = widget.session;
    final user = email.text.trim(), secret = password.text;
    try {
      try {
        // An email fallback on a shared register must stay at its outlet.
        await session.login(user, secret, outletId: session.me['outlet_id']);
      } on ApiError catch (e) {
        if (e.code != 'choose_outlet' || !mounted) rethrow;
        final choices = (e.details['outlets'] as List? ?? []).cast<Map>();
        setState(() => busy = false);
        final picked = await showModalBottomSheet<String>(
          isScrollControlled: true,
          useSafeArea: true,
          context: context,
          builder: (_) => _OutletPicker(choices),
        );
        if (!mounted || picked == null) return;
        setState(() => busy = true);
        await session.login(user, secret, outletId: picked);
      }
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final owner = widget.ownerTools;
    final paired = s.me['outlet_id'] != null;
    final title = owner ? 'Kelola usaha' : 'Buka kasir';
    return Scaffold(
      appBar: AppBar(),
      body: SafeArea(
        child: AutofillGroup(
          child: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 520),
              child: ListView(
                padding: const EdgeInsets.fromLTRB(24, 8, 24, 24),
                children: [
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(borderRadius: BorderRadius.circular(18), color: context.accentSoft),
                      child: Icon(
                        owner ? Icons.storefront_outlined : Icons.point_of_sale_outlined,
                        size: 30,
                        color: context.accentDeep,
                      ),
                    ),
                  ),
                  const SizedBox(height: 18),
                  Text(title, style: T.amountL),
                  const SizedBox(height: 8),
                  Text(
                    owner
                        ? (paired
                              ? 'Konfirmasi akun pemilik atau admin untuk mengelola ${s.me['business_name']}. Shift dan outlet HP ini tetap sama.'
                              : 'Gunakan akun pemilik atau admin. Anda bisa mengatur outlet dan kasir tanpa membuka shift.')
                        : (paired
                              ? 'Masuk di ${s.outletLabel} dengan akun Anda.'
                              : 'Gunakan email kasir atau pemilik yang bertugas di outlet.'),
                    style: T.body.copyWith(color: context.palette.muted),
                  ),
                  if (!paired && !owner) ...[
                    const SizedBox(height: 20),
                    OutlinedButton.icon(
                      onPressed: busy
                          ? null
                          : () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => PairScreen(session: s))),
                      icon: const Icon(Icons.pin_outlined),
                      label: const Text('Pakai kode dari pemilik'),
                    ),
                    const SizedBox(height: 16),
                    Row(
                      children: [
                        const Expanded(child: Divider()),
                        Text('  atau  ', style: context.caption),
                        const Expanded(child: Divider()),
                      ],
                    ),
                  ],
                  const SizedBox(height: 24),
                  TextField(
                    controller: email,
                    enabled: !busy,
                    keyboardType: TextInputType.emailAddress,
                    autocorrect: false,
                    autofillHints: const [AutofillHints.username],
                    textInputAction: TextInputAction.next,
                    decoration: const InputDecoration(
                      labelText: 'Email',
                      hintText: 'nama@contoh.com',
                      prefixIcon: Icon(Icons.mail_outline),
                    ),
                  ),
                  const SizedBox(height: 16),
                  TextField(
                    controller: password,
                    enabled: !busy,
                    obscureText: hide,
                    autocorrect: false,
                    enableSuggestions: false,
                    autofillHints: const [AutofillHints.password],
                    textInputAction: TextInputAction.done,
                    onSubmitted: (_) => submit(),
                    decoration: InputDecoration(
                      labelText: 'Password',
                      prefixIcon: const Icon(Icons.lock_outline),
                      suffixIcon: IconButton(
                        tooltip: hide ? 'Tampilkan password' : 'Sembunyikan password',
                        icon: Icon(hide ? Icons.visibility_outlined : Icons.visibility_off_outlined),
                        onPressed: () => setState(() => hide = !hide),
                      ),
                    ),
                  ),
                  const SizedBox(height: 24),
                  PrimaryButton(label: owner ? 'Masuk pemilik' : 'Masuk ke kasir', busy: busy, onPressed: submit),
                  if (!owner) ...[
                    const SizedBox(height: 16),
                    Text(
                      paired
                          ? 'Lupa PIN? Minta pemilik mengatur ulang PIN di menu Outlet & kasir.'
                          : 'Hanya punya PIN? Pasang HP dengan kode dari pemilik, lalu pilih nama Anda.',
                      style: context.caption,
                      textAlign: TextAlign.center,
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _OutletPicker extends StatefulWidget {
  const _OutletPicker(this.outlets);
  final List<Map> outlets;
  @override
  State<_OutletPicker> createState() => _OutletPickerState();
}

class _OutletPickerState extends State<_OutletPicker> {
  String query = '';
  @override
  Widget build(BuildContext context) {
    final matches = widget.outlets.where((o) => o['name'].toString().toLowerCase().contains(query)).toList();
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SafeArea(
        child: FractionallySizedBox(
          heightFactor: .78,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Padding(
                padding: EdgeInsets.fromLTRB(20, 20, 20, 6),
                child: Text('Pilih outlet', style: T.title),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 20),
                child: Text('HP ini akan dipasang di outlet yang Anda pilih.', style: context.caption),
              ),
              Padding(
                padding: const EdgeInsets.all(16),
                child: TextField(
                  decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Cari outlet'),
                  onChanged: (v) => setState(() => query = v.trim().toLowerCase()),
                ),
              ),
              Expanded(
                child: matches.isEmpty
                    ? const Center(child: Text('Outlet tidak ditemukan.'))
                    : ListView.builder(
                        itemCount: matches.length,
                        itemBuilder: (context, i) => ListTile(
                          leading: const Icon(Icons.storefront_outlined),
                          title: Text(matches[i]['name'], style: T.strong),
                          trailing: const Icon(Icons.chevron_right),
                          onTap: () => Navigator.pop(context, matches[i]['id']),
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
