import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../home_shell.dart';
import 'bill_screen.dart';
import 'receipt_screen.dart';

/// Pesanan: tables with their open bills, and today's orders.
class OrdersTab extends StatefulWidget {
  const OrdersTab({super.key, required this.session});
  final Session session;
  @override
  State<OrdersTab> createState() => OrdersTabState();
}

class OrdersTabState extends State<OrdersTab> {
  List<Map<String, dynamic>>? orders;
  List<Map<String, dynamic>> tables = [];
  String view = 'tables';

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    try {
      final r = await s.call(() => s.api.get('/orders'));
      final t = await s.call(() => s.api.get('/tables'));
      if (!mounted) return;
      setState(() {
        orders = (r['orders'] as List? ?? []).cast<Map<String, dynamic>>();
        tables = (t['tables'] as List? ?? []).cast<Map<String, dynamic>>();
      });
    } catch (e) {
      if (mounted) setState(() => orders ??= []);
    }
  }

  /// Open bills that are not on a listed table (take-away by name, or a
  /// table typed by hand).
  List<Map<String, dynamic>> get looseBills {
    final listed = {for (final t in tables) '${t['label']}'};
    return (orders ?? [])
        .where((o) => o['status'] == 'awaiting_payment' && !listed.contains('${o['table_label']}'))
        .toList();
  }

  Future<void> openBill(String orderId) async {
    final r = await Navigator.of(context).push<String>(
      MaterialPageRoute(builder: (_) => BillScreen(session: s, orderId: orderId)),
    );
    if (r == 'add' && mounted) HomeShell.of(context)?.go('checkout');
    reload();
  }

  void newOrderAt(String label) {
    s.cart.clear();
    s.cart.setType('dine_in');
    s.cart.setTable(label);
    HomeShell.of(context)?.go('checkout');
  }

  Future<void> openOrder(Map<String, dynamic> o) async {
    if (o['status'] == 'awaiting_payment') return openBill('${o['id']}');
    await Navigator.of(context).push(
      MaterialPageRoute(builder: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', fromHistory: true)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final list = orders;
    final waiting = list?.where((o) => o['status'] == 'awaiting_payment').length ?? 0;
    return Scaffold(
      appBar: homeBar(context, s, title: waiting > 0 ? 'Pesanan · $waiting belum dibayar' : 'Pesanan'),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: Segmented(
              options: const [('tables', 'Meja'), ('today', 'Hari ini')],
              value: view,
              onChanged: (v) => setState(() => view = v),
            ),
          ),
          Expanded(
            child: list == null
                ? const Center(child: CircularProgressIndicator())
                : RefreshIndicator(onRefresh: reload, child: view == 'tables' ? tablesView() : todayView(list)),
          ),
        ],
      ),
    );
  }

  Widget tablesView() {
    final w = MediaQuery.of(context).size.width;
    final loose = looseBills;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
      children: [
        if (tables.isEmpty)
          Padding(
            padding: EdgeInsets.symmetric(vertical: 12),
            child: Text(
              'Daftar meja belum diatur. Pemilik bisa mengaturnya di portal (Outlet → Meja). Tagihan terbuka tetap tampil di bawah.',
              style: context.caption,
            ),
          ),
        GridView.count(
          crossAxisCount: w >= 900 ? 5 : (w >= 600 ? 4 : 3),
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          mainAxisSpacing: 10,
          crossAxisSpacing: 10,
          childAspectRatio: 1.05,
          children: [for (final t in tables) _TableCard(t, onTap: () => tapTable(t))],
        ),
        if (loose.isNotEmpty) ...[
          const SectionLabel('Tagihan terbuka lainnya'),
          Panel(padding: EdgeInsets.zero, child: _OrderList(loose, onTap: openOrder)),
        ],
      ],
    );
  }

  void tapTable(Map<String, dynamic> t) {
    final bill = t['open_bill'] as Map?;
    if (bill == null) return newOrderAt('${t['label']}');
    openBill('${bill['order_id']}');
  }

  Widget todayView(List<Map<String, dynamic>> list) => ListView(
    padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
    children: [
      if (list.isEmpty)
        Padding(
          padding: EdgeInsets.all(40),
          child: Center(child: Text('Belum ada pesanan hari ini', style: context.caption)),
        )
      else
        Panel(padding: EdgeInsets.zero, child: _OrderList(list, onTap: openOrder)),
    ],
  );
}

class _TableCard extends StatelessWidget {
  const _TableCard(this.table, {required this.onTap});
  final Map<String, dynamic> table;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) {
    final bill = table['open_bill'] as Map?;
    final busy = bill != null;
    return InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: onTap,
      child: Ink(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: busy ? context.palette.waitSoft : context.palette.surface,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: busy ? context.palette.wait.withValues(alpha: .35) : context.palette.line),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('${table['label']}', style: T.heading, maxLines: 1, overflow: TextOverflow.ellipsis),
            const Spacer(),
            if (busy) ...[
              Text(rupiah(bill['total'] as num), style: T.strong.copyWith(fontFeatures: tnum)),
              Text('${bill['items']} item · ${hm(DateTime.parse('${bill['created_at']}'))}', style: context.caption),
            ] else
              Text('Kosong', style: context.caption),
          ],
        ),
      ),
    );
  }
}

class _OrderList extends StatelessWidget {
  const _OrderList(this.orders, {required this.onTap});
  final List<Map<String, dynamic>> orders;
  final void Function(Map<String, dynamic>) onTap;
  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (final (i, o) in orders.indexed) ...[
        if (i > 0) const Divider(),
        InkWell(
          onTap: () => onTap(o),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${o['number']}${'${o['table_label'] ?? ''}'.isEmpty ? '' : ' · ${o['table_label']}'}',
                        style: T.strong,
                      ),
                      Text(
                        '${hm(DateTime.parse('${o['created_at']}'))} · ${o['type'] == 'take_away' ? 'Bawa pulang' : 'Makan di sini'}',
                        style: context.caption,
                      ),
                    ],
                  ),
                ),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Text(rupiah(o['total'] as num), style: T.strong.copyWith(fontFeatures: tnum)),
                    const SizedBox(height: 4),
                    StatusPill('${o['status']}'),
                  ],
                ),
              ],
            ),
          ),
        ),
      ],
    ],
  );
}
