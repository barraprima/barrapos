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
  bool loading = true, failed = false;
  String query = '';

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    try {
      final p = await widget.session.people();
      if (mounted) {
        setState(() {
          people = p;
          failed = false;
          if (p.length < 6) query = '';
        });
      }
    } catch (e) {
      if (mounted) setState(() => failed = true);
    } finally {
      if (mounted) setState(() => loading = false);
    }
  }

  void emailLogin() =>
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => LoginScreen(session: widget.session)));

  Future<void> pick(Map<String, dynamic> p) async {
    if (p['has_pin'] != true) {
      emailLogin();
      return;
    }
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => PinEntryScreen(session: widget.session, person: p),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final visible = people.where((p) => p['name'].toString().toLowerCase().contains(query));
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 760),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(18, 16, 18, 8),
                  child: Row(
                    children: [
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              s.me['business_name'] ?? 'BarraPOS',
                              style: context.caption,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            Text(
                              s.me['outlet_name'] ?? 'Kasir',
                              style: T.heading,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(width: 8),
                      SoundChip(session: s, compact: true),
                    ],
                  ),
                ),
                Expanded(
                  child: RefreshIndicator(
                    onRefresh: load,
                    child: ListView(
                      physics: const AlwaysScrollableScrollPhysics(),
                      padding: const EdgeInsets.fromLTRB(18, 16, 18, 16),
                      children: [
                        const Text('Siapa yang bertugas?', style: T.title),
                        const SizedBox(height: 6),
                        Text('Pilih nama Anda untuk masuk ke kasir.', style: context.caption),
                        const SizedBox(height: 16),
                        if (people.length >= 6) ...[
                          TextField(
                            decoration: const InputDecoration(hintText: 'Cari nama', prefixIcon: Icon(Icons.search)),
                            onChanged: (v) => setState(() => query = v.trim().toLowerCase()),
                          ),
                          const SizedBox(height: 12),
                        ],
                        if (failed)
                          Panel(
                            child: Column(
                              children: [
                                Text(
                                  people.isEmpty
                                      ? 'Daftar petugas belum dapat dimuat.'
                                      : 'Menampilkan daftar terakhir. Hubungkan HP ke internet untuk masuk.',
                                ),
                                TextButton(onPressed: load, child: const Text('Coba lagi')),
                              ],
                            ),
                          ),
                        if (loading && people.isEmpty)
                          const LinearProgressIndicator()
                        else if (!failed && people.isEmpty)
                          const Panel(
                            child: Text('Belum ada petugas. Pemilik dapat menambahkan kasir lewat Kelola usaha.'),
                          )
                        else if (people.isNotEmpty && visible.isEmpty)
                          const Text('Nama tidak ditemukan.'),
                        for (final p in visible)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 10),
                            child: Panel(
                              padding: EdgeInsets.zero,
                              child: ListTile(
                                onTap: () => pick(p),
                                contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
                                leading: Avatar(p['name'], size: 44),
                                title: Text(p['name'], style: T.strong, maxLines: 2, overflow: TextOverflow.ellipsis),
                                subtitle: Text(roleLabel(p['role']), style: context.caption),
                                trailing: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Text(
                                      p['has_pin'] == true ? 'PIN' : 'Email',
                                      style: T.strong.copyWith(color: context.accentDeep),
                                    ),
                                    Icon(Icons.chevron_right, color: context.palette.faint),
                                  ],
                                ),
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
                const Divider(height: 1),
                Wrap(
                  alignment: WrapAlignment.center,
                  spacing: 8,
                  children: [
                    TextButton.icon(
                      onPressed: emailLogin,
                      icon: const Icon(Icons.mail_outline, size: 18),
                      label: const Text('Masuk via email'),
                    ),
                    TextButton.icon(
                      onPressed: () async {
                        await Navigator.push(
                          context,
                          MaterialPageRoute(builder: (_) => LoginScreen(session: s, ownerTools: true)),
                        );
                        if (mounted) await load();
                      },
                      icon: const Icon(Icons.storefront_outlined, size: 18),
                      label: const Text('Kelola usaha'),
                    ),
                  ],
                ),
              ],
            ),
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
    setState(() {
      busy = true;
      error = null;
    });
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
      appBar: AppBar(title: Text(widget.session.me['outlet_name'] ?? 'Buka kasir', style: T.heading)),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                children: [
                  Avatar(p['name'], size: 60),
                  const SizedBox(height: 10),
                  Text(p['name'], style: T.title, textAlign: TextAlign.center),
                  const SizedBox(height: 4),
                  Text('Masukkan PIN 4–6 angka', style: context.caption),
                  const SizedBox(height: 24),
                  PinPad(length: null, button: 'Masuk', error: error, busy: busy, onDone: submit),
                  TextButton(
                    onPressed: busy ? null : () => Navigator.pop(context),
                    child: const Text('Pilih petugas lain'),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
