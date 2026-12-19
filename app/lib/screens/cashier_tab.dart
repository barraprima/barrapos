import 'dart:math';

import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'home_shell.dart';
import 'qris_screen.dart';

/// Kasir: enter an amount, then show a dynamic QRIS or record cash.
class CashierTab extends StatefulWidget {
  const CashierTab({super.key, required this.session});
  final Session session;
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

  Future<void> qris() async {
    if (amount < 1000) return showError(context, 'Minimal Rp 1.000');
    setState(() => busy = true);
    try {
      final it = await widget.session.call(
        () => widget.session.api.post('/payment-intents', {
          'amount': amount,
          'note': note.text.trim(),
          'client_request_id': requestId(),
        }),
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
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Catat penjualan tunai?'),
        content: Text(
          '${rupiah(amount)}${note.text.trim().isEmpty ? '' : '\n${note.text.trim()}'}',
          style: const TextStyle(fontSize: 18),
        ),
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
        () => widget.session.api.post('/cash-sales', {
          'amount': amount,
          'note': note.text.trim(),
          'client_request_id': requestId(),
        }),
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
        appBar: AppBar(
          toolbarHeight: 72,
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(s.outletLabel, overflow: TextOverflow.ellipsis),
              Text(
                s.staffName ?? '',
                style: const TextStyle(fontSize: 15, color: C.muted, fontWeight: FontWeight.w400),
              ),
            ],
          ),
          actions: [
            Padding(
              padding: const EdgeInsets.only(right: 16),
              child: SoundChip(session: s),
            ),
          ],
        ),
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
                            const Text('Nominal pembayaran', style: TextStyle(color: C.muted, fontSize: 15)),
                            const SizedBox(height: 4),
                            Row(
                              crossAxisAlignment: CrossAxisAlignment.baseline,
                              textBaseline: TextBaseline.alphabetic,
                              children: [
                                const Text(
                                  'Rp ',
                                  style: TextStyle(fontSize: 22, fontWeight: FontWeight.w700, color: C.muted),
                                ),
                                Text(
                                  rupiah(amount, symbol: false),
                                  style: const TextStyle(fontSize: 44, fontWeight: FontWeight.w800),
                                ),
                              ],
                            ),
                            const SizedBox(height: 12),
                            const Text('Catatan (opsional)', style: TextStyle(color: C.muted, fontSize: 15)),
                            const SizedBox(height: 6),
                            TextField(
                              controller: note,
                              maxLength: 140,
                              decoration: const InputDecoration(hintText: 'mis. Meja 4, 2 kopi susu', counterText: ''),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 12),
                      Keypad(onKey: (k) => setState(() => amount = applyKey(amount, k))),
                      const Spacer(),
                      const SizedBox(height: 12),
                      Row(
                        children: [
                          Expanded(
                            flex: 2,
                            child: OutlineBtn(label: 'Tunai', onPressed: busy ? null : cash),
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            flex: 4,
                            child: PrimaryButton(
                              label: 'Tampilkan QRIS',
                              icon: Icons.qr_code_2,
                              busy: busy,
                              onPressed: amount >= 1000 ? qris : null,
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
