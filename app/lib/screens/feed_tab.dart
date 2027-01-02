import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'home_shell.dart';

/// Transaksi shift: every payment at this outlet since the shift opened.
class FeedTab extends StatefulWidget {
  const FeedTab({super.key, required this.session, this.embedded = false});
  final Session session;

  /// Inside another screen that has its own app bar (Pro: Lainnya).
  final bool embedded;
  @override
  State<FeedTab> createState() => FeedTabState();
}

class FeedTabState extends State<FeedTab> {
  List<Map<String, dynamic>> entries = [];
  String filter = 'all';
  String channel = 'all';
  bool loading = true;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    final since = widget.session.shift?['opened_at'] ?? DateTime.now().subtract(const Duration(hours: 24)).toUtc().toIso8601String();
    try {
      final r = await widget.session.call(() => widget.session.api.get('/feed?since=${Uri.encodeQueryComponent('$since')}'));
      if (mounted) setState(() => entries = (r['entries'] as List? ?? []).cast<Map<String, dynamic>>());
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => loading = false);
    }
  }

  bool isQris(Map e) => '${e['method']}'.startsWith('qris');

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final qris = entries.where(isQris).toList();
    final cash = entries.where((e) => e['method'] == 'cash').toList();
    int sum(List<Map<String, dynamic>> l) => l.fold(0, (a, e) => a + (e['amount'] as num).toInt());
    final shown = filter == 'qris'
        ? qris.where((e) => channel == 'all' || e['method'] == channel).toList()
        : filter == 'cash'
        ? cash
        : entries;
    final opened = s.shift?['opened_at'] != null ? hm(DateTime.parse('${s.shift!['opened_at']}')) : '';
    return Scaffold(
      appBar: widget.embedded
          ? null
          : homeBar(
              context,
              s,
              title: 'Transaksi',
              actions: [if (opened.isNotEmpty) Center(child: Text('sejak $opened  ', style: context.caption))],
            ),
      body: RefreshIndicator(
        onRefresh: reload,
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Panel(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Total shift · ${entries.length} transaksi', style: TextStyle(color: context.palette.muted)),
                  const SizedBox(height: 4),
                  Text(rupiah(sum(entries)), style: const TextStyle(fontSize: 30, fontWeight: FontWeight.w800)),
                ],
              ),
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(child: _Tile('QR Payment · ${qris.length}', rupiah(sum(qris)))),
                const SizedBox(width: 12),
                Expanded(child: _Tile('Cash · ${cash.length}', rupiah(sum(cash)))),
              ],
            ),
            const SizedBox(height: 14),
            _Choices(
              values: const {'all': 'Semua', 'cash': 'Cash', 'qris': 'QR Payment'},
              value: filter,
              select: (k) => setState(() {
                filter = k;
                channel = 'all';
              }),
            ),
            if (filter == 'qris') ...[
              const SizedBox(height: 6),
              _Choices(
                values: const {'all': 'Semua channel', 'qris_dynamic': 'QRIS', 'qris_static': 'QRIS Static'},
                value: channel,
                select: (k) => setState(() => channel = k),
              ),
            ],
            if (filter != 'all' && !loading)
              Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Text('${shown.length} transaksi · ${rupiah(sum(shown))}', style: T.strong),
              ),
            const SizedBox(height: 12),
            if (loading)
              const Padding(
                padding: EdgeInsets.all(32),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (shown.isEmpty)
              Padding(
                padding: EdgeInsets.all(32),
                child: Center(
                  child: Text('Belum ada transaksi', style: TextStyle(color: context.palette.muted)),
                ),
              )
            else
              Panel(
                padding: EdgeInsets.zero,
                child: Column(
                  children: [
                    for (var i = 0; i < shown.length; i++) ...[if (i > 0) Divider(height: 1, color: context.palette.line), _Row(shown[i])],
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Choices extends StatelessWidget {
  const _Choices({required this.values, required this.value, required this.select});
  final Map<String, String> values;
  final String value;
  final ValueChanged<String> select;
  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 8,
    children: [
      for (final choice in values.entries)
        ChoiceChip(
          label: Text(choice.value),
          selected: value == choice.key,
          showCheckmark: false,
          selectedColor: context.palette.navyInk,
          labelStyle: TextStyle(color: value == choice.key ? Colors.white : context.palette.muted, fontWeight: FontWeight.w600),
          backgroundColor: context.palette.surface,
          side: BorderSide(color: context.palette.line),
          shape: const StadiumBorder(),
          onSelected: (_) => select(choice.key),
        ),
    ],
  );
}

class _Tile extends StatelessWidget {
  const _Tile(this.label, this.value);
  final String label, value;
  @override
  Widget build(BuildContext context) => Panel(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: TextStyle(color: context.palette.muted)),
        const SizedBox(height: 4),
        FittedBox(
          fit: BoxFit.scaleDown,
          child: Text(value, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w800)),
        ),
      ],
    ),
  );
}

class _Row extends StatelessWidget {
  const _Row(this.e);
  final Map<String, dynamic> e;
  @override
  Widget build(BuildContext context) {
    final method = '${e['method']}';
    final qris = method.startsWith('qris');
    final at = hm(DateTime.parse('${e['occurred_at']}'));
    final note = '${e['note'] ?? ''}';
    final label = switch (method) {
      'cash' => 'Tunai',
      'qris_static' => 'QRIS Static',
      'qris_dynamic' => 'QRIS',
      _ => method,
    };
    final title = note.isNotEmpty ? note : label;
    final sub = [at, if (note.isNotEmpty) label, if (qris) issuerLabel('${e['issuer'] ?? ''}')].where((v) => v.isNotEmpty).join(' · ');
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            alignment: Alignment.center,
            decoration: BoxDecoration(color: qris ? context.accentSoft : context.palette.field, borderRadius: BorderRadius.circular(10)),
            child: Text(
              qris ? 'QR' : 'Rp',
              style: TextStyle(color: qris ? context.accent : context.palette.muted, fontWeight: FontWeight.w700),
            ),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600),
                  overflow: TextOverflow.ellipsis,
                ),
                Text(sub, style: TextStyle(color: context.palette.muted)),
              ],
            ),
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(rupiah(e['amount'] as num), style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700)),
              Text(
                'Lunas',
                style: TextStyle(color: context.palette.paid, fontWeight: FontWeight.w600),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
