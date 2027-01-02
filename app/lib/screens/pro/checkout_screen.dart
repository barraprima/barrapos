import 'package:flutter/material.dart';

import '../../core/api.dart';
import '../../core/cart.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import 'pay.dart';

/// The bill: lines, dine in / take away, table, discount, then pay now or
/// save to a table (open bill). In append mode it only sends new items to
/// an existing open bill.
class CheckoutScreen extends StatefulWidget {
  const CheckoutScreen({super.key, required this.session, this.embedded = false});
  final Session session;

  /// The bill panel on a tablet, beside the menu: never pops itself.
  final bool embedded;
  @override
  State<CheckoutScreen> createState() => _CheckoutScreenState();
}

class _CheckoutScreenState extends State<CheckoutScreen> {
  bool busy = false;

  Session get s => widget.session;
  Cart get cart => s.cart;

  bool canIncrease(CartLine line) {
    if (line.custom) return true;
    final id = line.item['id'];
    final current = s.menu?.items.where((i) => i['id'] == id).firstOrNull ?? line.item;
    final limit =
        (current['has_choice_inventory'] == true ? (current['stock']?['quantity']) : current['sellable']) as int?;
    for (final g in current['option_groups'] as List? ?? []) {
      for (final o in g['options'] as List) {
        if (o['sellable'] != null &&
            line.options.any((v) => v['id'] == o['id']) &&
            cart.optionQty(o['id']) >= o['sellable']) {
          return false;
        }
      }
    }
    if ((Cart.remainingCombination(current, line.options, cart) ?? 1) <= 0) return false;
    return limit == null || cart.qtyOf(id) < limit;
  }

  Future<void> editTable() async {
    final v = await pickTable(context, s, current: cart.table);
    if (v != null) cart.setTable(v);
  }

  Future<void> editDiscount() async {
    var v = cart.discount;
    final r = await showModalBottomSheet<int>(
      context: context,
      isScrollControlled: true,
      backgroundColor: context.palette.surface,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('Diskon (rupiah)', style: TextStyle(color: context.palette.muted)),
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
      final order = await s.call(() => s.api.post('/orders', cart.toOrder()));
      s.loadMenu();
      return order;
    } on ApiError catch (e) {
      if (!mounted) return null;
      if (e.code == 'insufficient_stock' || e.code == 'sold_out' || e.code == 'item_unavailable') {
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
    final t = previewTotals(cart.subtotal, cart.discount, s.serviceBp, s.pb1Bp);
    final method = await pickPayMethod(context, s, t.total);
    if (method == null || !mounted) return;
    setState(() => busy = true);
    try {
      final order = await placeOrder();
      if (order == null || !mounted) return;
      await payOrder(context, s, order, method);
    } catch (e) {
      if (e is ApiError && e.code == 'insufficient_stock') s.loadMenu();
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  /// Open bill: save the order to a table without paying.
  Future<void> saveToTable() async {
    if (cart.table.isEmpty) {
      await editTable();
      if (cart.table.isEmpty || !mounted) return;
    }
    setState(() => busy = true);
    try {
      try {
        await s.call(() => s.api.post('/orders', cart.toOrder(sendToKitchen: true)));
      } on ApiError catch (e) {
        if (e.code != 'table_busy' || !mounted) rethrow;
        final ok = await showDialog<bool>(
          context: context,
          builder: (c) => AlertDialog(
            title: Text('${cart.table} masih punya tagihan'),
            content: const Text('Tambahkan item ini ke tagihan yang sudah ada?'),
            actions: [
              TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
              FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Tambahkan')),
            ],
          ),
        );
        if (ok != true) return;
        await s.call(() => s.api.post('/orders/${e.details['order_id']}/lines', cart.toAddLines()));
      }
      if (!mounted) return;
      toast(context, 'Disimpan ke ${cart.table}');
      s.loadMenu();
      cart.clear();
    } catch (e) {
      if (e is ApiError && e.code == 'insufficient_stock') s.loadMenu();
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  /// Append mode: send the new items to the open bill.
  Future<void> sendToBill() async {
    final target = cart.appendTo!;
    setState(() => busy = true);
    try {
      await s.call(() => s.api.post('/orders/${target.id}/lines', cart.toAddLines()));
      if (!mounted) return;
      toast(context, 'Pesanan tambahan dikirim ke ${target.label}');
      s.loadMenu();
      cart.clear();
    } catch (e) {
      if (e is ApiError && e.code == 'insufficient_stock') s.loadMenu();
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
        final append = cart.appendTo;
        if (cart.lines.isEmpty && widget.embedded) {
          return Container(
            color: context.palette.surface,
            alignment: Alignment.center,
            padding: const EdgeInsets.all(24),
            child: Text(
              append == null ? 'Pilih menu untuk mulai pesanan' : 'Pilih menu untuk ditambah ke ${append.label}',
              textAlign: TextAlign.center,
              style: context.caption,
            ),
          );
        }
        if (cart.lines.isEmpty) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            // Only when this screen is on top: the receipt screen clears the
            // cart while this one is still below it.
            if (mounted && ModalRoute.of(context)?.isCurrent == true) Navigator.of(context).pop();
          });
        }
        return Scaffold(
          backgroundColor: widget.embedded ? context.palette.surface : null,
          appBar: AppBar(
            automaticallyImplyLeading: !widget.embedded,
            backgroundColor: widget.embedded ? context.palette.surface : null,
            title: Text(append == null ? 'Pesanan baru' : 'Tambah ke ${append.label}'),
            actions: [
              if (append == null)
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
                      if (append == null)
                        SegmentedButton<String>(
                          segments: const [
                            ButtonSegment(value: 'dine_in', label: Text('Makan di sini')),
                            ButtonSegment(value: 'take_away', label: Text('Bawa pulang')),
                          ],
                          selected: {cart.type},
                          showSelectedIcon: false,
                          onSelectionChanged: (v) => cart.setType(v.first),
                        ),
                      if (append == null) const SizedBox(height: 12),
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
                                              style: TextStyle(color: context.palette.muted),
                                            ),
                                          Text(rupiah(l.total), style: TextStyle(color: context.palette.muted)),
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
                                      onPressed: canIncrease(l) ? () => cart.setQty(l, l.qty + 1) : null,
                                      icon: const Icon(Icons.add),
                                    ),
                                  ],
                                ),
                              ),
                              Divider(height: 1, color: context.palette.line),
                            ],
                            if (append == null)
                              TextButton.icon(
                                onPressed: editDiscount,
                                icon: const Icon(Icons.sell_outlined),
                                label: Text(cart.discount > 0 ? 'Diskon ${rupiah(cart.discount)}' : 'Tambah diskon'),
                              ),
                          ],
                        ),
                      ),
                      if (append == null) ...[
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
                              Divider(color: context.palette.line, height: 1),
                              KV('Total', rupiah(t.total), bold: true),
                            ],
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.all(16),
                  child: append != null
                      ? SizedBox(
                          width: double.infinity,
                          child: PrimaryButton(
                            label: 'Kirim ke ${append.label}',
                            icon: Icons.send_outlined,
                            busy: busy,
                            onPressed: cart.lines.isEmpty ? null : sendToBill,
                          ),
                        )
                      : Row(
                          children: [
                            if (cart.type == 'dine_in') ...[
                              Expanded(
                                flex: 2,
                                child: OutlineBtn(
                                  label: 'Simpan ke meja',
                                  onPressed: busy || cart.lines.isEmpty ? null : saveToTable,
                                ),
                              ),
                              const SizedBox(width: 12),
                            ],
                            Expanded(
                              flex: 3,
                              child: PrimaryButton(
                                label: 'Bayar · ${rupiah(t.total)}',
                                busy: busy,
                                onPressed: cart.lines.isEmpty ? null : pay,
                              ),
                            ),
                          ],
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
