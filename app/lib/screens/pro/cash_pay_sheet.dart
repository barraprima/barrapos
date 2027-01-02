import 'dart:math';

import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// Cash for an order: amount received, quick amounts, change. Returns the
/// paid order.
/// With [partial] (Split), less than the bill is accepted; the rest is paid
/// by QRIS.
Future<Map<String, dynamic>?> showCashPaySheet(BuildContext context, Session s, Map<String, dynamic> order, {bool partial = false}) =>
    showModalBottomSheet<Map<String, dynamic>>(
      context: context,
      isScrollControlled: true,
      builder: (_) => _CashPay(session: s, order: order, partial: partial),
    );

class _CashPay extends StatefulWidget {
  const _CashPay({required this.session, required this.order, this.partial = false});
  final Session session;
  final Map<String, dynamic> order;
  final bool partial;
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
        () => widget.session.api.post('/orders/${widget.order['id']}/pay/cash', {'tendered': tendered, 'client_request_id': crid}),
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
    padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(widget.partial ? 'Split · bagian tunai' : 'Tunai · Pesanan ${widget.order['number']}', style: T.title),
        Text('Tagihan ${rupiah(due)}', style: context.caption),
        const SizedBox(height: 12),
        Text(widget.partial ? 'Dibayar tunai' : 'Uang diterima', style: context.caption),
        Amount(tendered),
        if (widget.partial && tendered > 0 && tendered < due)
          Text(
            due - tendered < 1000 || due - tendered > 10000000
                ? 'Sisa QRIS harus antara Rp1.000 dan Rp10.000.000.'
                : 'Sisa ${rupiah(due - tendered)} dibayar dengan QRIS',
            style: T.strong.copyWith(color: context.palette.wait),
          )
        else if (tendered >= due)
          Text('Kembalian ${rupiah(tendered - due)}', style: T.heading.copyWith(color: context.palette.paid)),
        const SizedBox(height: 8),
        if (!widget.partial)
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
          child: PrimaryButton(
            label: widget.partial && tendered < due ? 'Terima tunai, lanjut QRIS' : 'Terima tunai',
            busy: busy,
            onPressed: tendered >= due || (widget.partial && tendered > 0 && due - tendered >= 1000 && due - tendered <= 10000000)
                ? pay
                : null,
          ),
        ),
      ],
    ),
  );
}
