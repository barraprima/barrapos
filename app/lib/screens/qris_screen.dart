import 'dart:async';

import 'package:flutter/material.dart';
import 'package:qr_flutter/qr_flutter.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'paid_screen.dart';

/// Dynamic QRIS for one amount. Paid only when the phone announces it.
class QrisScreen extends StatefulWidget {
  const QrisScreen({super.key, required this.session, required this.intent, this.onPaid});
  final Session session;
  final Map<String, dynamic> intent;

  /// Screen to show once paid (Pro orders show the receipt).
  final Widget Function(PaymentEvent p)? onPaid;
  @override
  State<QrisScreen> createState() => _QrisScreenState();
}

class _QrisScreenState extends State<QrisScreen> {
  late final DateTime expires = DateTime.parse('${widget.intent['expires_at']}');
  late final String id = '${widget.intent['id']}';
  late Duration left = expires.difference(DateTime.now());
  String status = 'pending';
  Timer? tick, poll;
  StreamSubscription<PaymentEvent>? sub;
  bool done = false;

  @override
  void initState() {
    super.initState();
    widget.session.showingIntent = id;
    sub = widget.session.payments.listen((p) {
      if (p.intentId == id) paid(p);
    });
    tick = Timer.periodic(const Duration(seconds: 1), (_) {
      setState(() => left = expires.difference(DateTime.now()));
      if (left.isNegative && status == 'pending') setState(() => status = 'expired');
    });
    // Fallback when the push connection is down.
    poll = Timer.periodic(const Duration(seconds: 8), (_) => check(quiet: true));
  }

  @override
  void dispose() {
    tick?.cancel();
    poll?.cancel();
    sub?.cancel();
    if (widget.session.showingIntent == id) widget.session.showingIntent = null;
    super.dispose();
  }

  void paid(PaymentEvent p) {
    if (done || !mounted) return;
    done = true;
    Navigator.of(context).pushReplacement(
      MaterialPageRoute(
        builder: (_) =>
            widget.onPaid?.call(p) ??
            PaidScreen(session: widget.session, payment: p, note: '${widget.intent['note'] ?? ''}'),
      ),
      result: true,
    );
  }

  Future<void> check({bool quiet = false}) async {
    try {
      final it = await widget.session.api.get('/payment-intents/$id');
      final st = '${it['status']}';
      if (st == 'paid' || st == 'paid_late') {
        paid(
          PaymentEvent({
            'payment_id': it['payment_id'],
            'amount': it['amount'],
            'method': 'qris_dynamic',
            'intent_id': id,
            'paid_at': it['paid_at'],
          }),
        );
      } else if (mounted) {
        setState(() => status = st);
        if (!quiet) {
          ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Belum ada pembayaran')));
        }
      }
    } catch (e) {
      if (!quiet && mounted) showError(context, e);
    }
  }

  Future<void> cancel() async {
    try {
      await widget.session.api.post('/payment-intents/$id/cancel');
    } catch (_) {
      // Leaving is still fine: the QR expires on its own.
    }
    if (mounted) Navigator.of(context).pop(false);
  }

  @override
  Widget build(BuildContext context) {
    final qr = '${widget.intent['qr_string'] ?? ''}';
    final img = '${widget.intent['qr_image_url'] ?? ''}';
    final note = '${widget.intent['note'] ?? ''}';
    final expired = status != 'pending';
    final mm = two(left.inMinutes.clamp(0, 99)), ss = two(left.inSeconds.remainder(60).clamp(0, 59));
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) cancel();
      },
      child: Scaffold(
        appBar: AppBar(
          leading: BackButton(onPressed: cancel),
          title: const Text('Scan untuk bayar'),
        ),
        body: SafeArea(
          child: Column(
            children: [
              Expanded(
                child: ListView(
                  padding: const EdgeInsets.all(16),
                  children: [
                    Center(
                      child: Text('Total bayar', style: TextStyle(color: context.palette.muted, fontSize: 15)),
                    ),
                    Center(
                      child: Text(
                        rupiah(widget.intent['amount'] as num),
                        style: const TextStyle(fontSize: 34, fontWeight: FontWeight.w800),
                      ),
                    ),
                    if (note.isNotEmpty)
                      Center(
                        child: Text(note, style: TextStyle(color: context.palette.muted, fontSize: 15)),
                      ),
                    const SizedBox(height: 16),
                    Center(
                      child: Panel(
                        padding: const EdgeInsets.all(20),
                        child: Column(
                          children: [
                            const Row(
                              children: [
                                Text(
                                  'QRIS',
                                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800, letterSpacing: 2),
                                ),
                              ],
                            ),
                            const SizedBox(height: 12),
                            Opacity(
                              opacity: expired ? .15 : 1,
                              child: ColoredBox(
                                color: Colors.white,
                                child: qr.isNotEmpty
                                    ? QrImageView(data: qr, size: 260, padding: const EdgeInsets.all(16))
                                    : Image.network(img, width: 260, height: 260),
                              ),
                            ),
                            const SizedBox(height: 12),
                            Text(widget.session.outletLabel, style: const TextStyle(fontWeight: FontWeight.w600)),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(height: 16),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Icon(Icons.circle, size: 10, color: expired ? context.palette.problem : context.accent),
                        const SizedBox(width: 8),
                        Text(
                          expired ? (status == 'cancelled' ? 'Dibatalkan' : 'Kedaluwarsa') : 'Menunggu pembayaran · ',
                          style: TextStyle(fontSize: 16, color: context.palette.muted),
                        ),
                        if (!expired)
                          Text('$mm:$ss', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
                      ],
                    ),
                    const SizedBox(height: 16),
                    Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: context.palette.waitSoft,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: context.palette.warnLine),
                      ),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Icon(Icons.warning_amber_rounded, color: context.palette.wait),
                          SizedBox(width: 10),
                          Expanded(
                            child: Text(
                              'Jangan terima screenshot bukti bayar. Pesanan lunas hanya setelah HP berbunyi.',
                              style: TextStyle(color: context.palette.wait, fontSize: 15, height: 1.35),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Expanded(
                      child: OutlineBtn(label: expired ? 'Kembali' : 'Batalkan', onPressed: cancel),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: OutlineBtn(label: 'Cek status', color: context.accent, fill: context.accentSoft, onPressed: check),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
