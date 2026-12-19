import 'package:flutter/material.dart';

import '../../core/api.dart';
import '../../core/cart.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../qris_screen.dart';
import 'cash_pay_sheet.dart';
import 'receipt_screen.dart';

/// Pesanan baru: lines, dine in / take away, table, discount, payment.
class CheckoutScreen extends StatefulWidget {
  const CheckoutScreen({super.key, required this.session});
  final Session session;
  @override
  State<CheckoutScreen> createState() => _CheckoutScreenState();
}

class _CheckoutScreenState extends State<CheckoutScreen> {
  String method = 'qris';
  bool busy = false;

  Session get s => widget.session;
  Cart get cart => s.cart;

  Future<void> editTable() async {
    final c = TextEditingController(text: cart.table);
    final v = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Nomor meja'),
        content: TextField(
          controller: c,
          autofocus: true,
          decoration: const InputDecoration(hintText: 'mis. 4 atau Teras 2'),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, ''), child: const Text('Tanpa meja')),
          FilledButton(onPressed: () => Navigator.pop(ctx, c.text.trim()), child: const Text('Simpan')),
        ],
      ),
    );
    if (v != null) cart.setTable(v.isEmpty ? '' : (v.toLowerCase().startsWith('meja') ? v : 'Meja $v'));
  }

  Future<void> editDiscount() async {
    var v = cart.discount;
    final r = await showModalBottomSheet<int>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text('Diskon (rupiah)', style: TextStyle(color: C.muted)),
              Text(rupiah(v), style: const TextStyle(fontSize: 32, fontWeight: FontWeight.w800)),
              Keypad(keyHeight: 50, onKey: (k) => set(() => v = applyKey(v, k, max: cart.subtotal))),
              const SizedBox(height: 8),
              SizedBox(
                width: double.infinity,
                child: PrimaryButton(label: 'Simpan', onPressed: () => Navigator.pop(c, v)),
              ),
            ],
          ),
        ),
      ),
    );
    if (r != null) cart.setDiscount(r);
  }

  /// Creates the order (idempotent for the same cart) and returns it.
  Future<Map<String, dynamic>?> placeOrder() async {
    try {
      return await s.call(() => s.api.post('/orders', cart.toOrder()));
    } on ApiError catch (e) {
      if (!mounted) return null;
      if (e.code == 'sold_out' || e.code == 'item_unavailable') {
        s.loadMenu();
        showError(context, '${e.message}. Menu diperbarui, periksa pesanan.');
      } else if (e.code == 'plan_required') {
        showError(context, 'Outlet ini belum Pro. Minta pemilik mengaktifkan di portal.');
      } else {
        showError(context, e);
      }
      return null;
    }
  }

  Future<void> pay() async {
    setState(() => busy = true);
    try {
      final order = await placeOrder();
      if (order == null || !mounted) return;
      if (method == 'qris') {
        final q = await s.call(() => s.api.post('/orders/${order['id']}/pay/qris', {}));
        if (!mounted) return;
        await Navigator.of(context).push(
          MaterialPageRoute(
            builder: (_) => QrisScreen(
              session: s,
              intent: {
                ...q,
                'amount': order['total'],
                'note': 'Pesanan ${order['number']}${cart.table.isEmpty ? '' : ' · ${cart.table}'}',
              },
              onPaid: (_) => ReceiptScreen(session: s, orderId: '${order['id']}'),
            ),
          ),
        );
      } else {
        final paid = await showCashPaySheet(context, s, order);
        if (paid != null && mounted) {
          Navigator.of(context).pushReplacement(
            MaterialPageRoute(
              builder: (_) => ReceiptScreen(session: s, orderId: '${paid['id']}', order: paid),
            ),
          );
        }
      }
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: cart,
      builder: (context, _) {
        final t = previewTotals(cart.subtotal, cart.discount, s.serviceBp, s.pb1Bp);
        if (cart.lines.isEmpty) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            // Only when this screen is on top: the receipt screen clears the
            // cart while this one is still below it.
            if (mounted && ModalRoute.of(context)?.isCurrent == true) Navigator.of(context).pop();
          });
        }
        return Scaffold(
          appBar: AppBar(
            title: const Text('Pesanan baru'),
            actions: [
              Padding(
                padding: const EdgeInsets.only(right: 12),
                child: OutlinedButton(onPressed: editTable, child: Text(cart.table.isEmpty ? '+ Meja' : cart.table)),
              ),
            ],
          ),
          body: SafeArea(
            child: Column(
              children: [
                Expanded(
                  child: ListView(
                    padding: const EdgeInsets.all(16),
                    children: [
                      SegmentedButton<String>(
                        segments: const [
                          ButtonSegment(value: 'dine_in', label: Text('Makan di sini')),
                          ButtonSegment(value: 'take_away', label: Text('Bawa pulang')),
                        ],
                        selected: {cart.type},
                        showSelectedIcon: false,
                        onSelectionChanged: (v) => cart.setType(v.first),
                      ),
                      const SizedBox(height: 12),
                      Panel(
                        padding: EdgeInsets.zero,
                        child: Column(
                          children: [
                            for (final l in cart.lines) ...[
                              Padding(
                                padding: const EdgeInsets.fromLTRB(16, 12, 8, 12),
                                child: Row(
                                  children: [
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Text(
                                            '${l.item['name']}',
                                            style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
                                          ),
                                          if (l.optionText.isNotEmpty || l.note.isNotEmpty)
                                            Text(
                                              [l.optionText, l.note].where((x) => x.isNotEmpty).join(' · '),
                                              style: const TextStyle(color: C.muted),
                                            ),
                                          Text(rupiah(l.total), style: const TextStyle(color: C.muted)),
                                        ],
                                      ),
                                    ),
                                    IconButton.outlined(
                                      onPressed: () => cart.setQty(l, l.qty - 1),
                                      icon: const Icon(Icons.remove),
                                    ),
                                    SizedBox(
                                      width: 36,
                                      child: Text(
                                        '${l.qty}',
                                        textAlign: TextAlign.center,
                                        style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                                      ),
                                    ),
                                    IconButton.outlined(
                                      onPressed: () => cart.setQty(l, l.qty + 1),
                                      icon: const Icon(Icons.add),
                                    ),
                                  ],
                                ),
                              ),
                              const Divider(height: 1, color: C.line),
                            ],
                            TextButton.icon(
                              onPressed: editDiscount,
                              icon: const Icon(Icons.sell_outlined),
                              label: Text(cart.discount > 0 ? 'Diskon ${rupiah(cart.discount)}' : 'Tambah diskon'),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 12),
                      Panel(
                        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                        child: Column(
                          children: [
                            KV('Subtotal', rupiah(cart.subtotal)),
                            if (cart.discount > 0) KV('Diskon', '-${rupiah(cart.discount)}'),
                            if (t.service > 0)
                              KV('Service ${s.serviceBp / 100}%'.replaceAll('.0%', '%'), rupiah(t.service)),
                            if (t.tax > 0) KV('PB1 ${s.pb1Bp / 100}%'.replaceAll('.0%', '%'), rupiah(t.tax)),
                            const Divider(color: C.line, height: 1),
                            KV('Total', rupiah(t.total), bold: true),
                          ],
                        ),
                      ),
                      const SectionLabel('Metode bayar'),
                      Row(
                        children: [
                          for (final (k, label) in [('qris', 'QRIS'), ('cash', 'Tunai')]) ...[
                            Expanded(
                              child: OutlineBtn(
                                label: label,
                                color: method == k ? C.blue : C.ink,
                                fill: method == k ? C.blueSoft : null,
                                onPressed: () => setState(() => method = k),
                              ),
                            ),
                            if (k == 'qris') const SizedBox(width: 12),
                          ],
                        ],
                      ),
                    ],
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.all(16),
                  child: SizedBox(
                    width: double.infinity,
                    child: PrimaryButton(
                      label: method == 'qris'
                          ? 'Tampilkan QRIS · ${rupiah(t.total)}'
                          : 'Terima tunai · ${rupiah(t.total)}',
                      busy: busy,
                      onPressed: cart.lines.isEmpty ? null : pay,
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}
