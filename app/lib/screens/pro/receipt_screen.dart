import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/native.dart';
import '../../core/receipt.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// Lunas: receipt preview, print, send to WhatsApp, next order.
class ReceiptScreen extends StatefulWidget {
  const ReceiptScreen({
    super.key,
    required this.session,
    required this.orderId,
    this.order,
    this.fromHistory = false,
    this.clearCart = true,
  });
  final Session session;

  /// False when paying an open bill: the cart may hold another order.
  final bool clearCart;
  final String orderId;
  final Map<String, dynamic>? order;
  final bool fromHistory;
  @override
  State<ReceiptScreen> createState() => _ReceiptScreenState();
}

class _ReceiptScreenState extends State<ReceiptScreen> {
  Map<String, dynamic>? order;
  final phone = TextEditingController();

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    order = widget.order;
    if (!widget.fromHistory && widget.clearCart) s.cart.clear();
    load();
  }

  bool autoPrinted = false;

  Future<void> load() async {
    try {
      final o = await s.api.get('/orders/${widget.orderId}');
      if (mounted) setState(() => order = o);
      if (mounted && !widget.fromHistory && !autoPrinted && s.autoPrint && o['status'] == 'paid') {
        autoPrinted = true;
        print();
      }
    } catch (e) {
      if (mounted && order == null) showError(context, e);
    }
  }

  List<String> lines([int width = 32]) => receiptLines(order!, s.me, cashier: s.staffName ?? '', width: width);

  Future<void> print() async {
    try {
      await Native.printReceipt(lines(await Native.printerWidth()));
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Struk dicetak')));
    } catch (e) {
      if (mounted) showError(context, 'Printer belum siap. Atur di Pengaturan → Printer.');
    }
  }

  void whatsapp() {
    var p = phone.text.replaceAll(RegExp(r'\D'), '');
    if (p.startsWith('0')) p = '62${p.substring(1)}';
    if (p.length < 9) return showError(context, 'Nomor WhatsApp tidak valid');
    final text = Uri.encodeComponent('```\n${lines().join('\n')}\n```');
    Native.openUrl('https://wa.me/$p?text=$text');
  }

  @override
  Widget build(BuildContext context) {
    final o = order;
    if (o == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final paid = o['status'] == 'paid';
    final pays = (o['payments'] as List? ?? []).cast<Map<String, dynamic>>();
    final how = pays
        .map((p) => p['method'] == 'cash' ? 'Tunai' : 'QRIS ${issuerLabel('${p['issuer'] ?? ''}')}')
        .toSet()
        .join(' + ');
    return Scaffold(
      body: Column(
        children: [
          Container(
            width: double.infinity,
            color: paid ? const Color(0xFF137243) : const Color(0xFF985009),
            padding: EdgeInsets.fromLTRB(20, MediaQuery.of(context).padding.top + 16, 20, 16),
            child: Row(
              children: [
                CircleAvatar(
                  backgroundColor: Colors.white,
                  child: Icon(paid ? Icons.check_rounded : Icons.schedule, color: paid ? const Color(0xFF137243) : const Color(0xFF985009)),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${paid
                            ? 'Lunas'
                            : o['status'] == 'cancelled'
                            ? 'Dibatalkan'
                            : 'Belum dibayar'} · ${rupiah(o['total'] as num)}',
                        style: const TextStyle(color: Colors.white, fontSize: 20, fontWeight: FontWeight.w800),
                      ),
                      Text(
                        'Pesanan ${o['number']}${how.isEmpty ? '' : ' · $how'}',
                        style: const TextStyle(color: Colors.white),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                Panel(
                  child: Text(
                    lines().join('\n'),
                    style: const TextStyle(fontFamily: 'monospace', fontSize: 13, height: 1.35),
                  ),
                ),
                const SizedBox(height: 16),
                const Text('Kirim struk ke WhatsApp', style: TextStyle(fontWeight: FontWeight.w600)),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: phone,
                        keyboardType: TextInputType.phone,
                        decoration: const InputDecoration(hintText: '08xx xxxx xxxx'),
                      ),
                    ),
                    const SizedBox(width: 8),
                    FilledButton(
                      style: FilledButton.styleFrom(backgroundColor: context.palette.navyInk, minimumSize: const Size(80, 50)),
                      onPressed: whatsapp,
                      child: const Text('Kirim'),
                    ),
                  ],
                ),
              ],
            ),
          ),
          SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  Expanded(
                    flex: 2,
                    child: OutlineBtn(label: 'Cetak', icon: Icons.print_outlined, onPressed: print),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 3,
                    child: PrimaryButton(
                      label: widget.fromHistory ? 'Tutup' : 'Pesanan baru',
                      onPressed: () => Navigator.of(context).popUntil((r) => r.isFirst),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
