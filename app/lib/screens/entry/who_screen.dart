import 'package:flutter/material.dart';

import '../../core/api.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../home_shell.dart';
import '../login_screen.dart';
import 'pin_pad.dart';

/// "Siapa yang bertugas?": the lock screen of a set-up phone. Tap a name,
/// enter the PIN. The phone keeps announcing payments here.
class WhoScreen extends StatefulWidget {
  const WhoScreen({super.key, required this.session});
  final Session session;
  @override
  State<WhoScreen> createState() => _WhoScreenState();
}

class _WhoScreenState extends State<WhoScreen> {
  late List<Map<String, dynamic>> people = widget.session.cachedPeople;
  bool loading = true;

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    try {
      final p = await widget.session.people();
      if (mounted) setState(() => people = p);
    } catch (e) {
      if (mounted && people.isEmpty) showError(context, e);
    } finally {
      if (mounted) setState(() => loading = false);
    }
  }

  void emailLogin() =>
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => LoginScreen(session: widget.session)));

  Future<void> pick(Map<String, dynamic> p) async {
    if (p['has_pin'] != true) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text('${p['name']} belum punya PIN'),
          content: const Text('Masuk sekali dengan email dan password, lalu buat PIN. Atau minta pemilik membuatkan PIN.'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Masuk dengan email')),
          ],
        ),
      );
      if (ok == true) emailLogin();
      return;
    }
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => PinEntryScreen(session: widget.session, person: p)));
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return Scaffold(
      appBar: AppBar(
        title: Text(s.outletLabel.isEmpty ? 'BarraPOS' : s.outletLabel, style: T.heading),
        actions: [Padding(padding: const EdgeInsets.only(right: 12), child: SoundChip(session: s))],
      ),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: load,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 16),
            children: [
              const Text('Siapa yang bertugas?', style: T.amountL),
              const SizedBox(height: 6),
              Text('Pilih nama Anda, lalu masukkan PIN.', style: TextStyle(color: context.palette.muted, fontSize: 15)),
              const SizedBox(height: 20),
              if (loading && people.isEmpty) const Center(child: CircularProgressIndicator()),
              GridView.count(
                crossAxisCount: MediaQuery.of(context).size.width > 700 ? 5 : 3,
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                mainAxisSpacing: 12,
                crossAxisSpacing: 12,
                childAspectRatio: .9,
                children: [
                  for (final p in people)
                    InkWell(
                      borderRadius: BorderRadius.circular(14),
                      onTap: () => pick(p),
                      child: Ink(
                        decoration: BoxDecoration(
                          color: context.palette.surface,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: context.palette.line),
                        ),
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            Avatar('${p['name']}', size: 52),
                            const SizedBox(height: 10),
                            Padding(
                              padding: const EdgeInsets.symmetric(horizontal: 6),
                              child: Text(
                                '${p['name']}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: T.strong,
                              ),
                            ),
                            Text(roleLabel('${p['role']}'), style: context.caption),
                          ],
                        ),
                      ),
                    ),
                ],
              ),
              const SizedBox(height: 24),
              Center(
                child: TextButton(onPressed: emailLogin, child: const Text('Masuk dengan email dan password')),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

String roleLabel(String r) => switch (r) {
  'owner' => 'Pemilik',
  'admin' => 'Admin',
  'area_manager' => 'Manajer area',
  'outlet_manager' => 'Manajer outlet',
  _ => 'Kasir',
};

class PinEntryScreen extends StatefulWidget {
  const PinEntryScreen({super.key, required this.session, required this.person});
  final Session session;
  final Map<String, dynamic> person;
  @override
  State<PinEntryScreen> createState() => _PinEntryScreenState();
}

class _PinEntryScreenState extends State<PinEntryScreen> {
  String? error;
  bool busy = false;

  Future<void> submit(String pin) async {
    setState(() => busy = true);
    try {
      await widget.session.pinLogin('${widget.person['user_id']}', pin);
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    } on ApiError catch (e) {
      if (!mounted) return;
      setState(() {
        error = switch (e.code) {
          'invalid_pin' => 'PIN salah. Coba lagi.',
          'pin_locked' => 'Terlalu banyak PIN salah. Tunggu 5 menit.',
          _ => null,
        };
      });
      if (error == null) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = widget.person;
    return Scaffold(
      appBar: AppBar(),
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                children: [
                  Avatar('${p['name']}', size: 64),
                  const SizedBox(height: 12),
                  Text('${p['name']}', style: T.title),
                  const SizedBox(height: 4),
                  Text('Masukkan PIN', style: context.caption),
                  const Spacer(),
                  PinPad(length: null, button: 'Masuk', error: error, busy: busy, onDone: submit),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
