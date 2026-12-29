import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/format.dart';
import '../core/native.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Lunas: the only full-colour screen. Returns to the previous screen by
/// itself after a few seconds unless the cashier touches it.
class PaidScreen extends StatefulWidget {
  const PaidScreen({super.key, required this.session, required this.payment, this.note = ''});
  final Session session;
  final PaymentEvent payment;
  final String note;
  @override
  State<PaidScreen> createState() => _PaidScreenState();
}

class _PaidScreenState extends State<PaidScreen> {
  Timer? autoClose;

  PaymentEvent get payment => widget.payment;
  String get spoken => 'Pembayaran diterima, ${amountInWords(payment.amount)} rupiah';

  @override
  void initState() {
    super.initState();
    HapticFeedback.mediumImpact();
    autoClose = Timer(const Duration(seconds: 5), () {
      if (mounted && ModalRoute.of(context)?.isCurrent == true) Navigator.of(context).pop(true);
    });
  }

  @override
  void dispose() {
    autoClose?.cancel();
    super.dispose();
  }

  void hold() {
    if (autoClose?.isActive == true) setState(() => autoClose?.cancel());
  }

  @override
  Widget build(BuildContext context) {
    final dynamicQr = payment.method == 'qris_dynamic';
    const white = TextStyle(color: Colors.white);
    String ref(String id) => id.length > 10 ? id.substring(id.length - 10) : id;
    return Listener(
      onPointerDown: (_) => hold(),
      child: Scaffold(
        backgroundColor: const Color(0xFF15803D),
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              children: [
                const Spacer(),
                CircleAvatar(
                  radius: 40,
                  backgroundColor: Colors.white,
                  child: const Icon(Icons.check_rounded, color: Color(0xFF15803D), size: 52),
                ),
                const SizedBox(height: 20),
                Text('Lunas', style: T.title.merge(white)),
                const SizedBox(height: 4),
                Amount(payment.amount, style: T.amountXL, color: Colors.white),
                const SizedBox(height: 8),
                Text('${issuerLabel(payment.issuer)} via QRIS · ${hm(payment.paidAt)}', style: T.body.merge(white)),
                const SizedBox(height: 20),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                  decoration: BoxDecoration(
                    color: Colors.black.withValues(alpha: .15),
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: Row(
                    children: [
                      const Icon(Icons.volume_up_outlined, color: Colors.white, size: 20),
                      const SizedBox(width: 10),
                      Expanded(child: Text('“$spoken”', style: T.body.merge(white))),
                    ],
                  ),
                ),
                const Spacer(),
                Panel(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                  child: Column(
                    children: [
                      KV('Waktu bayar', fullTime(payment.paidAt)),
                      if (widget.note.isNotEmpty) KV('Catatan', widget.note),
                      if (dynamicQr && widget.session.staffName != null) KV('Kasir', widget.session.staffName!),
                      if (!dynamicQr) const KV('Jenis', 'QRIS stiker'),
                      KV('No. referensi', ref(payment.paymentId)),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      flex: 3,
                      child: OutlineBtn(
                        label: 'Ulangi suara',
                        icon: Icons.replay,
                        onPressed: () => Native.testSound(payment.amount),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      flex: 4,
                      child: SizedBox(
                        height: 56,
                        child: FilledButton(
                          style: FilledButton.styleFrom(backgroundColor: context.palette.navyInk),
                          onPressed: () => Navigator.of(context).pop(true),
                          child: Text(autoClose?.isActive == true ? 'Lanjut (otomatis)' : 'Lanjut'),
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Same spelling as the native announcer (NumberWords.kt).
String amountInWords(int n) {
  const ones = [
    '',
    'satu',
    'dua',
    'tiga',
    'empat',
    'lima',
    'enam',
    'tujuh',
    'delapan',
    'sembilan',
    'sepuluh',
    'sebelas',
  ];
  String w(int n) {
    if (n < 12) return ones[n];
    if (n < 20) return '${w(n - 10)} belas';
    if (n < 100) return '${w(n ~/ 10)} puluh ${w(n % 10)}';
    if (n < 200) return 'seratus ${w(n - 100)}';
    if (n < 1000) return '${w(n ~/ 100)} ratus ${w(n % 100)}';
    if (n < 2000) return 'seribu ${w(n - 1000)}';
    if (n < 1000000) return '${w(n ~/ 1000)} ribu ${w(n % 1000)}';
    if (n < 1000000000) return '${w(n ~/ 1000000)} juta ${w(n % 1000000)}';
    return '${w(n ~/ 1000000000)} miliar ${w(n % 1000000000)}';
  }

  return n == 0 ? 'nol' : w(n).trim().replaceAll(RegExp(r'\s+'), ' ');
}
