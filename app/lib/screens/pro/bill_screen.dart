import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import 'pay.dart';

/// An open bill: items by batch, totals, then Tambah, Bayar or Batalkan.
/// Pops with 'add' when the cashier goes to add items.
class BillScreen extends StatefulWidget {
  const BillScreen({super.key, required this.session, required this.orderId});
  final Session session;
  final String orderId;
  @override
  State<BillScreen> createState() => _BillScreenState();
}

class _BillScreenState extends State<BillScreen> {
  Map<String, dynamic>? order;
  bool busy = false;

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    try {
      final o = await s.call(() => s.api.get('/orders/${widget.orderId}'));
      if (mounted) setState(() => order = o);
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  String get label {
    final o = order!;
    final t = '${o['table_label'] ?? ''}';
    return t.isEmpty ? 'Pesanan ${o['number']}' : t;
  }

  void add() {
    if (s.cart.lines.isNotEmpty && s.cart.appendTo == null) {
      toast(context, 'Keranjang lain dikosongkan untuk menambah ke $label');
    }
    s.cart.startAppend('${order!['id']}', label);
    Navigator.pop(context, 'add');
  }

  Future<void> pay() async {
    final o = order!;
    final due = (o['total'] as num) - (o['paid_amount'] as num? ?? 0);
    final method = await pickPayMethod(context, s, due);
    if (method == null || !mounted) return;
    setState(() => busy = true);
    try {
      await payOrder(context, s, o, method, clearCart: false);
      if (!mounted) return;
      await load();
      if (mounted && order?['status'] == 'paid') Navigator.pop(context);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> cancel() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Batalkan tagihan $label?'),
        content: const Text('Semua item di tagihan ini dibatalkan. Tidak bisa dikembalikan.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Kembali')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: context.palette.problem),
            onPressed: () => Navigator.pop(c, true),
            child: const Text('Batalkan'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await s.call(() => s.api.post('/orders/${widget.orderId}/cancel'));
      s.loadMenu();
      if (mounted) Navigator.pop(context);
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final o = order;
    if (o == null) return Scaffold(appBar: AppBar(), body: const Center(child: CircularProgressIndicator()));
    final lines = (o['lines'] as List? ?? []).cast<Map<String, dynamic>>();
    final batches = <int, List<Map<String, dynamic>>>{};
    for (final l in lines) {
      batches.putIfAbsent((l['batch'] as num? ?? 1).toInt(), () => []).add(l);
    }
    final paid = (o['paid_amount'] as num? ?? 0);
    final open = o['status'] == 'awaiting_payment';
    num n(String k) => o[k] as num? ?? 0;
    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label),
            Text('${o['number']} · dibuka ${hm(DateTime.parse('${o['created_at']}'))}', style: context.caption),
          ],
        ),
        actions: [if (open && paid == 0) IconButton(onPressed: cancel, icon: const Icon(Icons.delete_outline))],
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          for (final b in batches.keys.toList()..sort()) ...[
            Row(
              children: [
                Expanded(child: SectionLabel(b == 1 ? 'Pesanan awal' : 'Tambahan $b')),
                if (kitchenLabel(o, b) != null)
                  Padding(padding: const EdgeInsets.only(top: 10), child: Text(kitchenLabel(o, b)!, style: context.caption)),
              ],
            ),
            Panel(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
              child: Column(
                children: [
                  for (final l in batches[b]!)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 10),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SizedBox(width: 32, child: Text('${l['qty']}×', style: T.strong)),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text('${l['name']}', style: T.strong),
                                if (optionText(l).isNotEmpty) Text(optionText(l), style: context.caption),
                              ],
                            ),
                          ),
                          Text(rupiah(l['line_total'] as num), style: T.body.copyWith(fontFeatures: tnum)),
                        ],
                      ),
                    ),
                ],
              ),
            ),
          ],
          const SizedBox(height: 12),
          Panel(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
            child: Column(
              children: [
                KV('Subtotal', rupiah(n('subtotal'))),
                if (n('discount') > 0) KV('Diskon', '−${rupiah(n('discount'))}'),
                if (n('service') > 0) KV('Service', rupiah(n('service'))),
                if (n('tax') > 0) KV('PB1', rupiah(n('tax'))),
                if (paid > 0) KV('Sudah dibayar', '−${rupiah(paid)}', color: context.palette.paid),
                const Divider(),
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 10),
                  child: Row(
                    children: [
                      const Expanded(child: Text('Total', style: T.heading)),
                      Amount(n('total') - paid),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      bottomNavigationBar: open
          ? SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Expanded(
                      flex: 2,
                      child: OutlineBtn(label: 'Tambah', icon: Icons.add, onPressed: busy ? null : add),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      flex: 3,
                      child: PrimaryButton(label: 'Bayar', busy: busy, onPressed: pay),
                    ),
                  ],
                ),
              ),
            )
          : null,
    );
  }

  /// Kitchen state of a batch: Dikirim ke dapur / Dimasak / Siap / Diantar.
  static String? kitchenLabel(Map<String, dynamic> o, int batch) {
    final b = (o['batches'] as List? ?? []).cast<Map>().where((x) => x['batch'] == batch);
    if (b.isEmpty || b.first['sent_at'] == null) return null;
    return switch ('${b.first['status']}') {
      'cooking' => 'Dimasak',
      'ready' => 'Siap diantar',
      'served' => 'Sudah diantar',
      _ => 'Dikirim ke dapur',
    };
  }

  static String optionText(Map<String, dynamic> l) => [
    ...(l['options'] as List? ?? []).map((o) => '${o['name']}'),
    if ('${l['note'] ?? ''}'.isNotEmpty) '${l['note']}',
  ].join(', ');
}
