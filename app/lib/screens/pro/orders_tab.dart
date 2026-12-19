import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../qris_screen.dart';
import 'cash_pay_sheet.dart';
import 'receipt_screen.dart';

/// Pesanan: today's orders of this outlet. Unpaid ones can be paid or
/// cancelled here.
class OrdersTab extends StatefulWidget {
  const OrdersTab({super.key, required this.session});
  final Session session;
  @override
  State<OrdersTab> createState() => OrdersTabState();
}

class OrdersTabState extends State<OrdersTab> {
  List<Map<String, dynamic>>? orders;

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    try {
      final r = await s.call(() => s.api.get('/orders'));
      if (mounted) setState(() => orders = (r['orders'] as List? ?? []).cast<Map<String, dynamic>>());
    } catch (e) {
      if (mounted) setState(() => orders ??= []);
    }
  }

  Future<void> open(Map<String, dynamic> o) async {
    if (o['status'] != 'awaiting_payment') {
      await Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', fromHistory: true),
        ),
      );
      return reload();
    }
    final action = await showModalBottomSheet<String>(
      context: context,
      backgroundColor: Colors.white,
      builder: (c) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: Text(
                'Pesanan ${o['number']} · ${rupiah(o['total'] as num)}',
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.qr_code_2),
              title: const Text('Bayar QRIS'),
              onTap: () => Navigator.pop(c, 'qris'),
            ),
            ListTile(
              leading: const Icon(Icons.payments_outlined),
              title: const Text('Bayar tunai'),
              onTap: () => Navigator.pop(c, 'cash'),
            ),
            ListTile(
              leading: const Icon(Icons.close, color: C.red),
              title: const Text('Batalkan pesanan', style: TextStyle(color: C.red)),
              onTap: () => Navigator.pop(c, 'cancel'),
            ),
          ],
        ),
      ),
    );
    if (!mounted || action == null) return;
    try {
      if (action == 'cancel') {
        await s.call(() => s.api.post('/orders/${o['id']}/cancel'));
      } else if (action == 'cash') {
        final full = await s.call(() => s.api.get('/orders/${o['id']}'));
        if (!mounted) return;
        final paid = await showCashPaySheet(context, s, full);
        if (paid != null && mounted) {
          await Navigator.of(context).push(
            MaterialPageRoute(
              builder: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', order: paid, fromHistory: true),
            ),
          );
        }
      } else {
        final q = await s.call(() => s.api.post('/orders/${o['id']}/pay/qris', {}));
        if (!mounted) return;
        await Navigator.of(context).push(
          MaterialPageRoute(
            builder: (_) => QrisScreen(
              session: s,
              intent: {...q, 'amount': o['total'], 'note': 'Pesanan ${o['number']}'},
              onPaid: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', fromHistory: true),
            ),
          ),
        );
      }
    } catch (e) {
      if (mounted) showError(context, e);
    }
    reload();
  }

  @override
  Widget build(BuildContext context) {
    final list = orders;
    final waiting = list?.where((o) => o['status'] == 'awaiting_payment').length ?? 0;
    return Scaffold(
      appBar: AppBar(
        toolbarHeight: 72,
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Pesanan hari ini'),
            Text(
              waiting > 0 ? '$waiting menunggu bayar' : 'Semua sudah dibayar',
              style: const TextStyle(fontSize: 15, color: C.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
      ),
      body: list == null
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: reload,
              child: list.isEmpty
                  ? ListView(
                      children: const [
                        Padding(
                          padding: EdgeInsets.all(40),
                          child: Center(
                            child: Text('Belum ada pesanan', style: TextStyle(color: C.muted)),
                          ),
                        ),
                      ],
                    )
                  : ListView(
                      padding: const EdgeInsets.all(16),
                      children: [
                        Panel(
                          padding: EdgeInsets.zero,
                          child: Column(
                            children: [
                              for (var i = 0; i < list.length; i++) ...[
                                if (i > 0) const Divider(height: 1, color: C.line),
                                InkWell(
                                  onTap: () => open(list[i]),
                                  child: Padding(
                                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                                    child: Row(
                                      children: [
                                        Expanded(
                                          child: Column(
                                            crossAxisAlignment: CrossAxisAlignment.start,
                                            children: [
                                              Text(
                                                '${list[i]['number']}${'${list[i]['table_label']}'.isEmpty ? '' : ' · ${list[i]['table_label']}'}',
                                                style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600),
                                              ),
                                              Text(
                                                '${hm(DateTime.parse('${list[i]['created_at']}'))} · ${list[i]['type'] == 'take_away' ? 'Bawa pulang' : 'Makan di sini'}',
                                                style: const TextStyle(color: C.muted),
                                              ),
                                            ],
                                          ),
                                        ),
                                        Column(
                                          crossAxisAlignment: CrossAxisAlignment.end,
                                          children: [
                                            Text(
                                              rupiah(list[i]['total'] as num),
                                              style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
                                            ),
                                            _Status('${list[i]['status']}'),
                                          ],
                                        ),
                                      ],
                                    ),
                                  ),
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
}

class _Status extends StatelessWidget {
  const _Status(this.status);
  final String status;
  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (status) {
      'paid' => ('Lunas', C.green),
      'cancelled' => ('Batal', C.muted),
      _ => ('Menunggu bayar', C.warn),
    };
    return Text(
      label,
      style: TextStyle(color: color, fontWeight: FontWeight.w600),
    );
  }
}
