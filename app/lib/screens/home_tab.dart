import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'home_shell.dart';
import 'pro/products_screen.dart';
import 'shift_tab.dart';

/// Home: today at a glance. Everyone sees the shift, the drawer, open bills
/// and the latest payments; owners and managers also see the outlet's day
/// and the last 7 days.
class HomeTab extends StatefulWidget {
  const HomeTab({super.key, required this.session});
  final Session session;
  @override
  State<HomeTab> createState() => HomeTabState();
}

class HomeTabState extends State<HomeTab> {
  Map<String, dynamic>? summary;
  List<Map<String, dynamic>> feed = [];
  List<Map<String, dynamic>> openBills = [];

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    final since = s.shift?['opened_at'] ?? DateTime.now().subtract(const Duration(hours: 24)).toUtc().toIso8601String();
    await Future.wait([
      () async {
        try {
          final r = await s.call(() => s.api.get('/feed?since=${Uri.encodeQueryComponent('$since')}'));
          feed = (r['entries'] as List? ?? []).cast<Map<String, dynamic>>();
        } catch (_) {}
      }(),
      if (s.manages)
        () async {
          try {
            summary = await s.call(() => s.api.get('/summary/today'));
          } catch (_) {}
        }(),
      if (s.pro)
        () async {
          try {
            final r = await s.call(() => s.api.get('/orders'));
            openBills = (r['orders'] as List? ?? [])
                .cast<Map<String, dynamic>>()
                .where((o) => o['status'] == 'awaiting_payment')
                .toList();
          } catch (_) {}
        }(),
      s.refreshShift(),
    ]);
    if (mounted) setState(() {});
  }

  void go(String tab) => HomeShell.of(context)?.go(tab);

  @override
  Widget build(BuildContext context) {
    final sh = s.shift ?? {};
    final shiftTotal = feed.fold<int>(0, (a, e) => a + (e['amount'] as num).toInt());
    final opened = sh['opened_at'] != null ? hm(DateTime.parse('${sh['opened_at']}')) : '';
    final billTotal = openBills.fold<num>(0, (a, o) => a + (o['total'] as num) - (o['paid_amount'] as num? ?? 0));
    final first = (s.staffName ?? '').split(' ').first;
    return Scaffold(
      appBar: homeBar(context, s, title: first.isEmpty ? 'Home' : 'Halo, $first'),
      body: RefreshIndicator(
        onRefresh: reload,
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            SalesSummary(
              outlet: s.manages && summary != null,
              total: s.manages && summary != null ? summary!['gross'] as num : shiftTotal,
              count: s.manages && summary != null ? (summary!['count'] as num? ?? 0) : feed.length,
              opened: opened,
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                _Quick(icon: Icons.point_of_sale, label: 'Kasir', onTap: () => go('checkout')),
                _Quick(
                  icon: Icons.north_east,
                  label: 'Kas keluar',
                  onTap: () async {
                    if (await showPettySheet(context, s, 'out') == true) reload();
                  },
                ),
                _Quick(icon: Icons.switch_account_outlined, label: 'Ganti kasir', onTap: s.switchPerson),
                if (s.manages && s.pro)
                  _Quick(
                    icon: Icons.restaurant_menu,
                    label: 'Produk',
                    onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => ProductsScreen(session: s))),
                  ),
              ],
            ),
            const SizedBox(height: 12),
            _Tile(
              icon: Icons.payments_outlined,
              title: 'Uang di laci',
              value: rupiah(sh['expected_cash'] as num? ?? 0),
              sub: 'Modal ${rupiah(sh['opening_cash'] as num? ?? 0)} · tunai ${rupiah(sh['cash_sales'] as num? ?? 0)}',
              onTap: () => go('shift'),
            ),
            if (s.pro)
              _Tile(
                icon: Icons.table_restaurant_outlined,
                title: openBills.isEmpty ? 'Tidak ada tagihan terbuka' : '${openBills.length} tagihan belum dibayar',
                value: openBills.isEmpty ? '' : rupiah(billTotal),
                sub: openBills.isEmpty ? 'Semua pesanan sudah dibayar' : openBills.map((o) => o['table_label'] ?? o['number']).take(4).join(', '),
                onTap: () => go('orders'),
                warn: openBills.isNotEmpty,
              ),
            if (s.manages && summary != null) ..._managerSection(summary!),
            const SectionLabel('Pembayaran terakhir'),
            if (feed.isEmpty)
              Text('Belum ada pembayaran di shift ini.', style: context.caption)
            else
              Panel(
                padding: EdgeInsets.zero,
                child: Column(
                  children: [
                    for (final (i, e) in feed.take(6).indexed) ...[
                      if (i > 0) const Divider(),
                      ListTile(
                        dense: true,
                        title: Text(
                          '${e['note'] ?? ''}'.isNotEmpty
                              ? '${e['note']}'
                              : (e['method'] == 'cash' ? 'Tunai' : 'QRIS ${issuerLabel('${e['issuer'] ?? ''}')}'),
                          style: T.strong,
                        ),
                        subtitle: Text(hm(DateTime.parse('${e['occurred_at']}')), style: context.caption),
                        trailing: Text(rupiah(e['amount'] as num), style: T.strong.copyWith(fontFeatures: tnum)),
                      ),
                    ],
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }

  List<Widget> _managerSection(Map<String, dynamic> d) {
    final days = (d['days'] as List? ?? []).cast<Map<String, dynamic>>();
    final maxDay = days.fold<int>(1, (a, x) => (x['gross'] as num).toInt() > a ? (x['gross'] as num).toInt() : a);
    const names = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
    return [
      const SectionLabel('7 hari terakhir'),
      Panel(
        child: SizedBox(
          height: 130,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              for (final (i, x) in days.indexed)
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.end,
                      children: [
                        Flexible(
                          child: FractionallySizedBox(
                            heightFactor: ((x['gross'] as num).toInt() / maxDay).clamp(.02, 1.0),
                            child: Container(
                              decoration: BoxDecoration(
                                color: i == days.length - 1 ? context.accent : context.palette.field,
                                borderRadius: BorderRadius.circular(6),
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(height: 6),
                        Text(names[(DateTime.tryParse('${x['business_day']}')?.weekday ?? 1) - 1], style: context.caption),
                      ],
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
      if ((d['petty_out'] as num? ?? 0) > 0 || (d['petty_in'] as num? ?? 0) > 0)
        Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Text(
            'Kas kecil hari ini: masuk ${rupiah(d['petty_in'] as num)} · keluar ${rupiah(d['petty_out'] as num)}',
            style: context.caption,
          ),
        ),
    ];
  }
}

class SalesSummary extends StatelessWidget {
  const SalesSummary({super.key, required this.outlet, required this.total, required this.count, required this.opened});
  final bool outlet;
  final num total, count;
  final String opened;

  @override
  Widget build(BuildContext context) => Container(
    clipBehavior: Clip.antiAlias,
    decoration: BoxDecoration(gradient: context.palette.gradient, borderRadius: BorderRadius.circular(20)),
    child: Stack(
      children: [
        Positioned(
          top: -62,
          right: -68,
          child: Container(
            width: 166,
            height: 166,
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              border: Border.all(color: const Color(0x28FFFFFF)),
              boxShadow: const [
                BoxShadow(color: Color(0x09FFFFFF), spreadRadius: 24),
                BoxShadow(color: Color(0x08FFFFFF), spreadRadius: 48),
              ],
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.all(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(outlet ? 'Penjualan outlet hari ini' : 'Penjualan shift ini',
                style: T.strong.copyWith(color: Colors.white)),
              const SizedBox(height: 6),
              FittedBox(
                alignment: Alignment.centerLeft,
                fit: BoxFit.scaleDown,
                child: Amount(total, style: T.amountXL, color: Colors.white),
              ),
              const SizedBox(height: 8),
              Text('$count transaksi${!outlet && opened.isNotEmpty ? '  ·  Sejak $opened' : ''}',
                style: T.caption.copyWith(color: Colors.white)),
            ],
          ),
        ),
      ],
    ),
  );
}

class _Quick extends StatelessWidget {
  const _Quick({required this.icon, required this.label, required this.onTap});
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => Expanded(
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 4),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: onTap,
        child: Ink(
          padding: const EdgeInsets.symmetric(vertical: 14),
          decoration: BoxDecoration(
            color: context.palette.surface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: context.palette.line),
          ),
          child: Column(
            children: [
              Icon(icon, color: context.accentDeep),
              const SizedBox(height: 6),
              Text(label, style: T.caption.copyWith(color: context.palette.ink, fontWeight: FontWeight.w600), textAlign: TextAlign.center),
            ],
          ),
        ),
      ),
    ),
  );
}

class _Tile extends StatelessWidget {
  const _Tile({
    required this.icon,
    required this.title,
    required this.value,
    required this.sub,
    required this.onTap,
    this.warn = false,
  });
  final IconData icon;
  final String title, value, sub;
  final VoidCallback onTap;
  final bool warn;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 10),
    child: InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: onTap,
      child: Ink(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: warn ? context.palette.waitSoft : context.palette.surface,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: warn ? context.palette.warnLine : context.palette.line),
        ),
        child: Row(
          children: [
            Icon(icon, color: warn ? context.palette.wait : context.palette.muted),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: T.strong),
                  Text(sub, style: context.caption, maxLines: 1, overflow: TextOverflow.ellipsis),
                ],
              ),
            ),
            if (value.isNotEmpty) Text(value, style: T.strong.copyWith(fontFeatures: tnum)),
            Icon(Icons.chevron_right, color: context.palette.faint),
          ],
        ),
      ),
    ),
  );
}
