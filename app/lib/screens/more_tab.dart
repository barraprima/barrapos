import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/native.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'entry/pin_pad.dart';
import 'device_style_screen.dart';
import 'feed_tab.dart';
import 'health_screen.dart';
import 'home_shell.dart';
import 'login_screen.dart';
import 'pro/inventory_screen.dart';
import 'pro/printer_screen.dart';
import 'pro/products_screen.dart';

/// Lainnya: device, sound, printer, people, plan.
class MoreTab extends StatefulWidget {
  const MoreTab({super.key, required this.session});
  final Session session;
  @override
  State<MoreTab> createState() => _MoreTabState();
}

class _MoreTabState extends State<MoreTab> {
  int issues = 0;

  @override
  void initState() {
    super.initState();
    countIssues();
  }

  Future<void> countIssues() async {
    final h = await Native.health();
    if (mounted) setState(() => issues = healthIssues(h, widget.session.connection).length);
  }

  Future<void> kitchenCode() async {
    final s = widget.session;
    try {
      final p = await s.call(() => s.api.post('/kitchen/pairing-codes'));
      if (!mounted) return;
      await showSheet<void>(
        context,
        title: 'Pasang layar dapur',
        builder: (c) => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Text(
              'Di HP atau tablet dapur: pasang BarraPOS, ketuk "Pasang layar dapur dengan kode", lalu masukkan kode ini.',
              style: T.body,
            ),
            const SizedBox(height: 20),
            Center(
              child: SelectableText(
                '${p['code']}',
                style: const TextStyle(fontFamily: mono, fontSize: 36, fontWeight: FontWeight.w600, letterSpacing: 6),
              ),
            ),
            const SizedBox(height: 8),
            Center(child: Text('Berlaku sampai ${hm(DateTime.parse('${p['expires_at']}'))}', style: context.caption)),
            const SizedBox(height: 20),
            PrimaryButton(label: 'Selesai', onPressed: () => Navigator.pop(c)),
          ],
        ),
      );
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Future<void> unpair() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Lepas HP ini dari outlet?'),
        content: const Text('HP ini berhenti mengumumkan pembayaran. Untuk memakai lagi, pasangkan dengan kode baru.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: const Color(0xFFB42318)),
            onPressed: () => Navigator.pop(c, true),
            child: const Text('Lepas'),
          ),
        ],
      ),
    );
    if (ok == true) await widget.session.unpair();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) => Scaffold(
        appBar: homeBar(context, s, title: 'Lainnya'),
        body: ListView(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
          children: [
            const _Label('Perangkat ini'),
            _Group([
              _Item(
                icon: Icons.smartphone,
                title: 'Cek perangkat',
                sub: 'Suara & koneksi',
                badge: issues > 0 ? '$issues perlu diperbaiki' : null,
                onTap: () async {
                  await Navigator.of(context).push(MaterialPageRoute(builder: (_) => HealthScreen(session: s)));
                  countIssues();
                },
              ),
              _Item(
                icon: Icons.tune_rounded,
                title: 'Suara & tampilan',
                sub: 'Nada pembayaran, ucapan nominal, warna',
                onTap: () =>
                    Navigator.of(context).push(MaterialPageRoute(builder: (_) => DeviceStyleScreen(session: s))),
              ),
            ]),
            if (s.pro) ...[
              const _Label('Pro'),
              _Group([
                if (s.manages)
                  _Item(
                    icon: Icons.restaurant_menu,
                    title: 'Produk',
                    sub: 'Tambah dan ubah menu, harga, dan pilihan',
                    onTap: () =>
                        Navigator.of(context).push(MaterialPageRoute(builder: (_) => ProductsScreen(session: s))),
                  ),
                if (s.manages)
                  _Item(
                    icon: Icons.inventory_2_outlined,
                    title: 'Inventori',
                    sub: 'Stok masuk, keluar, opname, dan riwayat',
                    onTap: () =>
                        Navigator.of(context).push(MaterialPageRoute(builder: (_) => InventoryScreen(session: s))),
                  ),
                if (s.manages)
                  _Item(
                    icon: Icons.table_restaurant_outlined,
                    title: 'Meja',
                    sub: 'Daftar meja outlet ini',
                    onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => _Tables(session: s))),
                  ),
                _Item(
                  icon: Icons.receipt_long_outlined,
                  title: 'Transaksi',
                  sub: 'Semua pembayaran hari ini, termasuk QRIS stiker',
                  onTap: () => Navigator.of(context).push(
                    MaterialPageRoute(
                      builder: (_) => Scaffold(
                        appBar: AppBar(title: const Text('Transaksi')),
                        body: FeedTab(session: s, embedded: true),
                      ),
                    ),
                  ),
                ),
                _Item(
                  icon: Icons.print_outlined,
                  title: 'Printer',
                  sub: s.autoPrint ? 'Struk dicetak otomatis' : 'Bluetooth, lebar kertas, cetak otomatis',
                  onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => PrinterScreen(session: s))),
                ),
              ]),
            ],
            const _Label('Pembayaran'),
            const _Group([
              _Item(
                icon: Icons.qr_code_2,
                title: 'QRIS statis (stiker)',
                sub: 'Diumumkan otomatis, kasir tidak perlu apa-apa',
              ),
              _Item(icon: Icons.payments_outlined, title: 'Tombol tunai', sub: 'Catat penjualan tunai di layar kasir'),
            ]),
            const _Label('Akun'),
            _Group([
              _Item(
                icon: Icons.switch_account_outlined,
                title: 'Ganti kasir',
                sub: 'Sedang bertugas: ${s.staffName ?? '-'}. Shift tetap terbuka.',
                onTap: s.switchPerson,
              ),
              _Item(
                icon: Icons.pin_outlined,
                title: 'Ubah PIN saya',
                sub: '4–6 angka untuk masuk di HP ini',
                onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => _ChangePin(session: s))),
              ),
              if (s.manages && s.pro)
                _Item(
                  icon: Icons.soup_kitchen_outlined,
                  title: 'Pasang layar dapur',
                  sub: 'HP atau tablet di dapur menerima pesanan',
                  onTap: kitchenCode,
                ),
              if (s.canSetUp)
                _Item(
                  icon: Icons.storefront_outlined,
                  title: 'Outlet & kasir',
                  sub: 'Atur outlet, akses kasir, dan PIN',
                  onTap: () => Navigator.of(
                    context,
                  ).push(MaterialPageRoute(builder: (_) => LoginScreen(session: s, ownerTools: true))),
                )
              else if (s.manages)
                const _Item(
                  icon: Icons.group_outlined,
                  title: 'Tim',
                  sub: 'Tambah kasir, atur outlet dan reset PIN di portal.barraprima.com',
                ),
              _Item(
                icon: Icons.sell_outlined,
                title: s.pro ? 'Paket Pro' : 'Paket Basic',
                sub: s.pro
                    ? (s.me['plan'] == 'pro'
                          ? 'Rp149.000 / outlet / bulan'
                          : 'Uji coba gratis sampai ${_date(s.me['pro_trial_until'])}')
                    : 'Rp49.000 / outlet / bulan · pemilik bisa mencoba Pro 30 hari di portal',
              ),
            ]),
            const _Label('Lainnya'),
            _Group([
              _Item(
                icon: Icons.link_off,
                title: 'Lepas HP ini dari outlet',
                sub: 'Untuk ganti HP atau pindah outlet',
                onTap: unpair,
              ),
            ]),
          ],
        ),
      ),
    );
  }
}

class _Label extends StatelessWidget {
  const _Label(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(4, 20, 4, 10),
    child: Text(text.toUpperCase(), style: context.sectionLabel),
  );
}

class _Group extends StatelessWidget {
  const _Group(this.items);
  final List<Widget> items;
  @override
  Widget build(BuildContext context) => Container(
    decoration: BoxDecoration(
      color: context.palette.surface,
      borderRadius: BorderRadius.circular(14),
      border: Border.all(color: context.palette.line),
    ),
    child: Column(
      children: [
        for (var i = 0; i < items.length; i++) ...[
          if (i > 0) Divider(height: 1, color: context.palette.line),
          items[i],
        ],
      ],
    ),
  );
}

class _Item extends StatelessWidget {
  const _Item({required this.icon, required this.title, required this.sub, this.badge, this.onTap});
  final IconData icon;
  final String title, sub;
  final String? badge;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            decoration: BoxDecoration(color: context.palette.field, borderRadius: BorderRadius.circular(10)),
            child: Icon(icon, color: context.palette.muted),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: T.strong),
                Text(sub, style: context.caption),
              ],
            ),
          ),
          if (badge != null)
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
              decoration: BoxDecoration(color: context.palette.waitSoft, borderRadius: BorderRadius.circular(20)),
              child: Text(
                badge!,
                style: TextStyle(color: context.palette.wait, fontWeight: FontWeight.w700, fontSize: 13),
              ),
            ),
          if (onTap != null) Icon(Icons.chevron_right, color: context.palette.faint),
        ],
      ),
    ),
  );
}

String _date(Object? iso) {
  final d = DateTime.tryParse('${iso ?? ''}');
  if (d == null) return '-';
  const m = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
  final l = d.toLocal();
  return '${l.day} ${m[l.month - 1]} ${l.year}';
}

class _ChangePin extends StatefulWidget {
  const _ChangePin({required this.session});
  final Session session;
  @override
  State<_ChangePin> createState() => _ChangePinState();
}

class _ChangePinState extends State<_ChangePin> {
  String? first, error;
  bool busy = false;
  final pad = GlobalKey<PinPadState>();

  Future<void> done(String pin) async {
    if (first == null) {
      setState(() => first = pin);
      pad.currentState?.clear();
      return;
    }
    if (pin != first) {
      setState(() {
        first = null;
        error = 'PIN tidak sama. Ulangi.';
      });
      return;
    }
    setState(() => busy = true);
    try {
      await widget.session.setPinOnly(pin);
      if (!mounted) return;
      toast(context, 'PIN baru disimpan');
      Navigator.pop(context);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(first == null ? 'PIN baru' : 'Ulangi PIN baru')),
    body: SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          children: [
            const Spacer(),
            PinPad(key: pad, error: error, busy: busy, onDone: done, button: first == null ? 'Lanjut' : 'Simpan PIN'),
          ],
        ),
      ),
    ),
  );
}

/// The outlet's tables, one per line.
class _Tables extends StatefulWidget {
  const _Tables({required this.session});
  final Session session;
  @override
  State<_Tables> createState() => _TablesState();
}

class _TablesState extends State<_Tables> {
  final text = TextEditingController();
  final count = TextEditingController();
  bool loading = true, busy = false;

  Session get s => widget.session;
  String get path => '/manage/outlets/${s.me['outlet_id']}/tables';

  @override
  void initState() {
    super.initState();
    () async {
      try {
        final r = await s.call(() => s.api.get(path));
        text.text = (r['tables'] as List? ?? []).map((t) => t['label']).join('\n');
      } catch (e) {
        if (mounted) showError(context, e);
      }
      if (mounted) setState(() => loading = false);
    }();
  }

  Future<void> save() async {
    setState(() => busy = true);
    try {
      final labels = text.text.split('\n').map((l) => l.trim()).where((l) => l.isNotEmpty).toList();
      await s.call(() => s.api.put(path, {'labels': labels}));
      if (!mounted) return;
      toast(context, '${labels.length} meja disimpan');
      Navigator.pop(context);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Meja')),
    body: loading
        ? const Center(child: CircularProgressIndicator())
        : ListView(
            padding: const EdgeInsets.all(16),
            children: [
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: count,
                      keyboardType: TextInputType.number,
                      decoration: const InputDecoration(hintText: 'Jumlah meja, mis. 12'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  OutlinedButton(
                    onPressed: () {
                      final n = int.tryParse(count.text) ?? 0;
                      if (n > 0) text.text = List.generate(n.clamp(1, 200), (i) => 'Meja ${i + 1}').join('\n');
                    },
                    child: const Text('Isi otomatis'),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              TextField(
                controller: text,
                maxLines: 14,
                decoration: const InputDecoration(hintText: 'Satu meja per baris'),
              ),
              const SizedBox(height: 8),
              Text('Urutan di sini sama dengan urutan di Pesanan. Nama bebas, mis. Teras 1.', style: context.caption),
            ],
          ),
    bottomNavigationBar: SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: PrimaryButton(label: 'Simpan', busy: busy, onPressed: save),
      ),
    ),
  );
}
