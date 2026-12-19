import 'dart:math';

import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/widgets.dart';

/// Record a cash sale from the Transaksi tab. Returns true when saved.
Future<bool?> showCashSheet(BuildContext context, Session session) => showModalBottomSheet<bool>(
  context: context,
  isScrollControlled: true,
  backgroundColor: Colors.white,
  shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(20))),
  builder: (_) => _CashSheet(session: session),
);

class _CashSheet extends StatefulWidget {
  const _CashSheet({required this.session});
  final Session session;
  @override
  State<_CashSheet> createState() => _CashSheetState();
}

class _CashSheetState extends State<_CashSheet> {
  int amount = 0;
  final note = TextEditingController();
  bool busy = false;
  final requestId = '${DateTime.now().microsecondsSinceEpoch}-${Random().nextInt(1 << 32)}';

  Future<void> save() async {
    setState(() => busy = true);
    try {
      await widget.session.call(
        () => widget.session.api.post('/cash-sales', {
          'amount': amount,
          'note': note.text.trim(),
          'client_request_id': requestId,
        }),
      );
      widget.session.refreshShift();
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(16, 20, 16, 16 + MediaQuery.of(context).viewInsets.bottom),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text('Catat penjualan tunai', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w700)),
        const SizedBox(height: 8),
        Text(rupiah(amount), style: const TextStyle(fontSize: 36, fontWeight: FontWeight.w800)),
        const SizedBox(height: 8),
        TextField(
          controller: note,
          decoration: const InputDecoration(hintText: 'Catatan (opsional)'),
        ),
        const SizedBox(height: 8),
        Keypad(keyHeight: 52, onKey: (k) => setState(() => amount = applyKey(amount, k))),
        const SizedBox(height: 8),
        SizedBox(
          width: double.infinity,
          child: PrimaryButton(label: 'Simpan', busy: busy, onPressed: amount > 0 ? save : null),
        ),
      ],
    ),
  );
}
