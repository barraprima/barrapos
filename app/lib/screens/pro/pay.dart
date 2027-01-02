import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../qris_screen.dart';
import 'cash_pay_sheet.dart';
import 'receipt_screen.dart';

/// Bayar: QRIS, Tunai or Split (part cash, the rest QRIS). Ends on the
/// receipt. Returns true when the order is fully paid.
Future<bool> payOrder(BuildContext context, Session s, Map<String, dynamic> order, String method, {bool clearCart = true}) async {
  var o = order;
  if (method == 'cash' || method == 'split') {
    final paid = await showCashPaySheet(context, s, o, partial: method == 'split');
    if (paid == null || !context.mounted) return false;
    o = paid;
    if (o['status'] == 'paid') {
      await Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', order: o, clearCart: clearCart),
        ),
      );
      return true;
    }
  }
  final due = (o['total'] as num).toInt() - (o['paid_amount'] as num? ?? 0).toInt();
  final q = await s.call(() => s.api.post('/orders/${o['id']}/pay/qris', {}));
  if (!context.mounted) return false;
  final table = '${o['table_label'] ?? ''}';
  final done = await Navigator.of(context).push<bool>(
    MaterialPageRoute(
      builder: (_) => QrisScreen(
        session: s,
        intent: {...q, 'amount': due, 'note': 'Pesanan ${o['number']}${table.isEmpty ? '' : ' · $table'}'},
        onPaid: (_) => ReceiptScreen(session: s, orderId: '${o['id']}', clearCart: clearCart),
      ),
    ),
  );
  return done == true;
}

/// QRIS / Tunai / Split picker.
Future<String?> pickPayMethod(BuildContext context, Session s, num total) async {
  await s.refreshMe();
  if (!context.mounted) return null;
  final qr = s.dynamicEnabled && total >= 1000 && total <= 10000000;
  return showSheet<String>(
    context,
    title: 'Bayar',
    builder: (c) => Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Amount(total),
        const SizedBox(height: 16),
        if (!s.cashEnabled && !qr)
          Text(
            s.dynamicEnabled
                ? 'Nominal QRIS harus antara Rp1.000 dan Rp10.000.000.'
                : 'Metode pembayaran belum tersedia. Hubungi pemilik outlet.',
          ),
        if (qr) PrimaryButton(label: 'Tampilkan QRIS', icon: Icons.qr_code_2, onPressed: () => Navigator.pop(c, 'qris')),
        if (s.cashEnabled && qr) const SizedBox(height: 10),
        if (s.cashEnabled) OutlineBtn(label: 'Terima tunai', icon: Icons.payments_outlined, onPressed: () => Navigator.pop(c, 'cash')),
        if (s.cashEnabled && s.dynamicEnabled && total > 1000) ...[
          const SizedBox(height: 10),
          OutlineBtn(label: 'Split: tunai + QRIS', icon: Icons.call_split, onPressed: () => Navigator.pop(c, 'split')),
        ],
      ],
    ),
  );
}

/// Tables of the outlet, with their state. Returns the label, or '' for
/// no table; null when cancelled.
Future<String?> pickTable(BuildContext context, Session s, {String current = ''}) async {
  List<Map<String, dynamic>> tables = [];
  try {
    final r = await s.call(() => s.api.get('/tables'));
    tables = (r['tables'] as List? ?? []).cast<Map<String, dynamic>>();
  } catch (_) {}
  if (!context.mounted) return null;
  final manual = TextEditingController(text: current);
  return showSheet<String>(
    context,
    title: 'Pilih meja',
    builder: (c) => Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (tables.isNotEmpty)
          ConstrainedBox(
            constraints: BoxConstraints(maxHeight: MediaQuery.of(c).size.height * .45),
            child: GridView.count(
              shrinkWrap: true,
              crossAxisCount: 4,
              mainAxisSpacing: 8,
              crossAxisSpacing: 8,
              childAspectRatio: 1.2,
              children: [
                for (final t in tables)
                  InkWell(
                    borderRadius: BorderRadius.circular(12),
                    onTap: () => Navigator.pop(c, '${t['label']}'),
                    child: Ink(
                      decoration: BoxDecoration(
                        color: t['open_bill'] != null ? context.palette.waitSoft : context.palette.surface,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(
                          color: t['label'] == current ? context.accent : context.palette.line,
                          width: t['label'] == current ? 2 : 1,
                        ),
                      ),
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Text('${t['label']}', style: T.strong, textAlign: TextAlign.center),
                          Text(t['open_bill'] != null ? 'Terisi' : 'Kosong', style: context.caption),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
          )
        else
          Text('Daftar meja belum diatur. Pemilik bisa mengaturnya di portal. Ketik nama meja:', style: context.caption),
        const SizedBox(height: 12),
        Row(
          children: [
            Expanded(
              child: TextField(
                controller: manual,
                decoration: const InputDecoration(hintText: 'mis. Meja 4 atau Teras 2'),
              ),
            ),
            const SizedBox(width: 8),
            FilledButton(
              onPressed: () {
                final v = manual.text.trim();
                Navigator.pop(c, v.isEmpty || RegExp(r'^\D').hasMatch(v) ? v : 'Meja $v');
              },
              child: const Text('Pakai'),
            ),
          ],
        ),
        TextButton(onPressed: () => Navigator.pop(c, ''), child: const Text('Tanpa meja')),
      ],
    ),
  );
}
