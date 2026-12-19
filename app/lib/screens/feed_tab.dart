import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'cash_sheet.dart';

/// Transaksi shift: every payment at this outlet since the shift opened.
class FeedTab extends StatefulWidget {
  const FeedTab({super.key, required this.session});
  final Session session;
  @override
  State<FeedTab> createState() => FeedTabState();
}

class FeedTabState extends State<FeedTab> {
  List<Map<String, dynamic>> entries = [];
  String filter = 'all';
  bool loading = true;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    final since =
        widget.session.shift?['opened_at'] ??
        DateTime.now().subtract(const Duration(hours: 24)).toUtc().toIso8601String();
    try {
      final r = await widget.session.call(
        () => widget.session.api.get('/feed?since=${Uri.encodeQueryComponent('$since')}'),
      );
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
        ? qris
        : filter == 'cash'
        ? cash
        : entries;
    final opened = s.shift?['opened_at'] != null ? hm(DateTime.parse('${s.shift!['opened_at']}')) : '';
    return Scaffold(
      appBar: AppBar(
        toolbarHeight: 72,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Transaksi shift'),
            Text(
              '${s.staffName ?? ''}${opened.isEmpty ? '' : ' · dibuka $opened'}',
              style: const TextStyle(fontSize: 15, color: C.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
        actions: [
          Padding(
            padding: const EdgeInsets.only(right: 16),
            child: OutlinedButton.icon(
              style: OutlinedButton.styleFrom(
                foregroundColor: C.ink,
                side: const BorderSide(color: C.line),
                minimumSize: const Size(0, 44),
              ),
              icon: const Icon(Icons.add),
              label: const Text('Catat tunai', style: TextStyle(fontWeight: FontWeight.w700)),
              onPressed: () async {
                if (await showCashSheet(context, s) == true) reload();
              },
            ),
          ),
        ],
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
                  Text('Total shift · ${entries.length} transaksi', style: const TextStyle(color: C.muted)),
                  const SizedBox(height: 4),
                  Text(rupiah(sum(entries)), style: const TextStyle(fontSize: 30, fontWeight: FontWeight.w800)),
                ],
              ),
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(child: _Tile('QRIS · ${qris.length}', rupiah(sum(qris)))),
                const SizedBox(width: 12),
                Expanded(child: _Tile('Tunai · ${cash.length}', rupiah(sum(cash)))),
              ],
            ),
            const SizedBox(height: 14),
            Row(
              children: [
                for (final (k, label) in [('all', 'Semua'), ('qris', 'QRIS'), ('cash', 'Tunai')])
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: ChoiceChip(
                      label: Text(label),
                      selected: filter == k,
                      showCheckmark: false,
                      selectedColor: C.ink,
                      labelStyle: TextStyle(color: filter == k ? Colors.white : C.muted, fontWeight: FontWeight.w600),
                      backgroundColor: Colors.white,
                      side: const BorderSide(color: C.line),
                      shape: const StadiumBorder(),
                      onSelected: (_) => setState(() => filter = k),
                    ),
                  ),
              ],
            ),
            const SizedBox(height: 12),
            if (loading)
              const Padding(
                padding: EdgeInsets.all(32),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (shown.isEmpty)
              const Padding(
                padding: EdgeInsets.all(32),
                child: Center(
                  child: Text('Belum ada transaksi', style: TextStyle(color: C.muted)),
                ),
              )
            else
              Panel(
                padding: EdgeInsets.zero,
                child: Column(
                  children: [
                    for (var i = 0; i < shown.length; i++) ...[
                      if (i > 0) const Divider(height: 1, color: C.line),
                      _Row(shown[i]),
                    ],
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Tile extends StatelessWidget {
  const _Tile(this.label, this.value);
  final String label, value;
  @override
  Widget build(BuildContext context) => Panel(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: const TextStyle(color: C.muted)),
        const SizedBox(height: 4),
        Text(value, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w800)),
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
    final title = note.isNotEmpty
        ? note
        : (method == 'qris_static'
              ? 'QRIS stiker'
              : qris
              ? 'QRIS'
              : 'Tunai');
    final sub = qris
        ? '$at · ${issuerLabel('${e['issuer'] ?? ''}')} · ${method == 'qris_static' ? 'statis' : 'dinamis'}'
        : '$at · tunai';
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 44,
            alignment: Alignment.center,
            decoration: BoxDecoration(color: qris ? C.blueSoft : C.field, borderRadius: BorderRadius.circular(10)),
            child: Text(
              qris ? 'QR' : 'Rp',
              style: TextStyle(color: qris ? C.blue : C.muted, fontWeight: FontWeight.w700),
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
                Text(sub, style: const TextStyle(color: C.muted)),
              ],
            ),
          ),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(rupiah(e['amount'] as num), style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700)),
              const Text(
                'Lunas',
                style: TextStyle(color: C.green, fontWeight: FontWeight.w600),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
