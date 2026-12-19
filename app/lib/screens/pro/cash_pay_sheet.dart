import 'dart:math';

import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// Cash for an order: amount received, quick amounts, change. Returns the
/// paid order.
Future<Map<String, dynamic>?> showCashPaySheet(BuildContext context, Session s, Map<String, dynamic> order) =>
    showModalBottomSheet<Map<String, dynamic>>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      builder: (_) => _CashPay(session: s, order: order),
    );

class _CashPay extends StatefulWidget {
  const _CashPay({required this.session, required this.order});
  final Session session;
  final Map<String, dynamic> order;
  @override
  State<_CashPay> createState() => _CashPayState();
}

class _CashPayState extends State<_CashPay> {
  int tendered = 0;
  bool busy = false;
  final crid = '${DateTime.now().microsecondsSinceEpoch}-${Random().nextInt(1 << 32)}';

  int get due => (widget.order['total'] as num).toInt() - (widget.order['paid_amount'] as num? ?? 0).toInt();

  List<int> get quick {
    final out = <int>{due};
    for (final step in [10000, 20000, 50000, 100000]) {
      final up = ((due + step - 1) ~/ step) * step;
      if (up > due) out.add(up);
    }
    return out.take(4).toList();
  }

  Future<void> pay() async {
    setState(() => busy = true);
    try {
      final o = await widget.session.call(
        () => widget.session.api.post('/orders/${widget.order['id']}/pay/cash', {
          'tendered': tendered,
          'client_request_id': crid,
        }),
      );
      widget.session.refreshShift();
      if (mounted) Navigator.pop(context, o);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(16),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Tunai · Pesanan ${widget.order['number']}',
          style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
        ),
        Text('Tagihan ${rupiah(due)}', style: const TextStyle(color: C.muted)),
        const SizedBox(height: 8),
        const Text('Uang diterima', style: TextStyle(color: C.muted)),
        Text(rupiah(tendered), style: const TextStyle(fontSize: 34, fontWeight: FontWeight.w800)),
        if (tendered >= due)
          Text(
            'Kembalian ${rupiah(tendered - due)}',
            style: const TextStyle(color: C.green, fontSize: 18, fontWeight: FontWeight.w700),
          ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          children: [
            for (final q in quick)
              ActionChip(label: Text(q == due ? 'Uang pas' : rupiah(q)), onPressed: () => setState(() => tendered = q)),
          ],
        ),
        Keypad(keyHeight: 48, onKey: (k) => setState(() => tendered = applyKey(tendered, k, max: 100000000))),
        const SizedBox(height: 8),
        SizedBox(
          width: double.infinity,
          child: PrimaryButton(label: 'Selesai', busy: busy, onPressed: tendered >= due ? pay : null),
        ),
      ],
    ),
  );
}
