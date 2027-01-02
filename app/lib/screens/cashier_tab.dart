import 'dart:math';

import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import '../core/cart.dart';
import 'home_shell.dart';
import 'pro/cash_pay_sheet.dart';
import 'pro/receipt_screen.dart';
import 'qris_screen.dart';

/// Kasir: enter an amount, then show a dynamic QRIS or record cash.
/// In Pro this is the Nominal mode of Kasir: the sale becomes an order with
/// one "Nominal" line, or the amount joins the cart.
class CashierTab extends StatefulWidget {
  const CashierTab({super.key, required this.session, this.embedded = false, this.onAddedToCart});
  final Session session;

  /// Inside Pro Kasir, under the Menu | Nominal switch (no app bar).
  final bool embedded;
  final VoidCallback? onAddedToCart;
  @override
  State<CashierTab> createState() => _CashierTabState();
}

class _CashierTabState extends State<CashierTab> {
  int amount = 0;
  final note = TextEditingController();
  bool busy = false;

  String requestId() => '${DateTime.now().microsecondsSinceEpoch}-${Random().nextInt(1 << 32)}';

  void reset() => setState(() {
    amount = 0;
    note.clear();
  });

  /// Pro: an order with one custom line, paid now.
  Future<Map<String, dynamic>> amountOrder() => widget.session.call(
    () => widget.session.api.post('/orders', {
      'client_request_id': requestId(),
      'type': 'take_away',
      'lines': [
        {'name': note.text.trim().isEmpty ? 'Nominal' : note.text.trim(), 'amount': amount},
      ],
    }),
  );

  Future<void> proPay(String method) async {
    final s = widget.session;
    setState(() => busy = true);
    try {
      final order = await amountOrder();
      if (!mounted) return;
      if (method == 'qris') {
        final q = await s.call(() => s.api.post('/orders/${order['id']}/pay/qris', {}));
        if (!mounted) return;
        await Navigator.of(context).push(
          MaterialPageRoute(
            builder: (_) => QrisScreen(
              session: s,
              intent: {...q, 'amount': order['total'], 'note': 'Pesanan ${order['number']}'},
              onPaid: (_) => ReceiptScreen(session: s, orderId: '${order['id']}'),
            ),
          ),
        );
      } else {
        final paid = await showCashPaySheet(context, s, order);
        if (paid != null && mounted) {
          await Navigator.of(context).push(
            MaterialPageRoute(
              builder: (_) => ReceiptScreen(session: s, orderId: '${paid['id']}', order: paid),
            ),
          );
        }
      }
      reset();
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  void addToCart() {
    if (amount <= 0) return;
    widget.session.cart.add(CartLine.custom(note.text.trim().isEmpty ? 'Nominal' : note.text.trim(), amount));
    toast(context, '${rupiah(amount)} masuk ke pesanan');
    reset();
    widget.onAddedToCart?.call();
  }

  Future<void> qris() async {
    if (amount < 1000) return showError(context, 'Minimal Rp 1.000');
    if (widget.session.pro) return proPay('qris');
    setState(() => busy = true);
    try {
      final it = await widget.session.call(
        () => widget.session.api.post('/payment-intents', {'amount': amount, 'note': note.text.trim(), 'client_request_id': requestId()}),
      );
      if (!mounted) return;
      final paid = await Navigator.of(context).push<bool>(
        MaterialPageRoute(
          builder: (_) => QrisScreen(session: widget.session, intent: it),
        ),
      );
      if (paid == true) reset();
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> cash() async {
    if (amount <= 0) return showError(context, 'Masukkan nominal dulu');
    if (widget.session.pro) return proPay('cash');
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Catat penjualan tunai?'),
        content: Text('${rupiah(amount)}${note.text.trim().isEmpty ? '' : '\n${note.text.trim()}'}', style: const TextStyle(fontSize: 18)),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Catat')),
        ],
      ),
    );
    if (ok != true) return;
    setState(() => busy = true);
    try {
      await widget.session.call(
        () => widget.session.api.post('/cash-sales', {'amount': amount, 'note': note.text.trim(), 'client_request_id': requestId()}),
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Tunai ${rupiah(amount)} dicatat')));
      widget.session.refreshShift();
      reset();
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) => Scaffold(
        appBar: widget.embedded ? null : homeBar(context, s),
        body: SafeArea(
          child: LayoutBuilder(
            builder: (context, box) => SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: ConstrainedBox(
                constraints: BoxConstraints(minHeight: box.maxHeight - 32),
                child: IntrinsicHeight(
                  child: Column(
                    children: [
                      Panel(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text('Nominal', style: context.caption),
                            const SizedBox(height: 4),
                            Amount(amount, style: T.amountXL),
                            const SizedBox(height: 12),
                            TextField(
                              controller: note,
                              maxLength: 140,
                              decoration: const InputDecoration(hintText: 'Catatan (opsional), mis. 2 kopi susu', counterText: ''),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 12),
                      Keypad(onKey: (k) => setState(() => amount = applyKey(amount, k))),
                      const Spacer(),
                      const SizedBox(height: 12),
                      if (s.pro)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 8),
                          child: TextButton.icon(
                            onPressed: amount > 0 && !busy ? addToCart : null,
                            icon: const Icon(Icons.add_shopping_cart),
                            label: const Text('Masukkan ke pesanan'),
                          ),
                        ),
                      Row(
                        children: [
                          if (!s.cashEnabled && !s.dynamicEnabled)
                            const Expanded(child: Text('Metode pembayaran belum tersedia. Hubungi pemilik outlet.')),
                          if (s.cashEnabled)
                            Expanded(
                              flex: 2,
                              child: OutlineBtn(label: 'Tunai', onPressed: busy ? null : cash),
                            ),
                          if (s.cashEnabled && s.dynamicEnabled) const SizedBox(width: 12),
                          if (s.dynamicEnabled)
                            Expanded(
                              flex: 4,
                              child: PrimaryButton(
                                label: 'Tampilkan QRIS',
                                icon: Icons.qr_code_2,
                                busy: busy,
                                onPressed: amount >= 1000 && amount <= 10000000 ? qris : null,
                              ),
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
