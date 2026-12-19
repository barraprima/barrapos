import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/native.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

class PaidScreen extends StatelessWidget {
  const PaidScreen({super.key, required this.session, required this.payment, this.note = ''});
  final Session session;
  final PaymentEvent payment;
  final String note;

  String get spoken => 'Pembayaran diterima, ${terbilang(payment.amount)} rupiah';

  @override
  Widget build(BuildContext context) {
    final dynamicQr = payment.method == 'qris_dynamic';
    return Scaffold(
      body: Column(
        children: [
          Container(
            width: double.infinity,
            color: C.green,
            padding: EdgeInsets.fromLTRB(24, MediaQuery.of(context).padding.top + 32, 24, 28),
            child: Column(
              children: [
                const CircleAvatar(
                  radius: 36,
                  backgroundColor: Colors.white,
                  child: Icon(Icons.check_rounded, color: C.green, size: 44),
                ),
                const SizedBox(height: 16),
                const Text(
                  'Pembayaran diterima',
                  style: TextStyle(color: Colors.white, fontSize: 20, fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 4),
                Text(
                  rupiah(payment.amount),
                  style: const TextStyle(color: Colors.white, fontSize: 42, fontWeight: FontWeight.w800),
                ),
                const SizedBox(height: 16),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                  decoration: BoxDecoration(
                    color: Colors.black.withValues(alpha: .15),
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: Row(
                    children: [
                      const Icon(Icons.volume_up_outlined, color: Colors.white, size: 20),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text('“$spoken”', style: const TextStyle(color: Colors.white, fontSize: 15)),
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
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                  child: Column(
                    children: [
                      KV('Waktu bayar', fullTime(payment.paidAt)),
                      const Divider(color: C.line, height: 1),
                      KV('Dibayar dari', '${issuerLabel(payment.issuer)} via QRIS'),
                      if (note.isNotEmpty) ...[const Divider(color: C.line, height: 1), KV('Catatan', note)],
                      if (dynamicQr && session.staffName != null) ...[
                        const Divider(color: C.line, height: 1),
                        KV('Kasir', session.staffName!),
                      ],
                      if (!dynamicQr) ...[
                        const Divider(color: C.line, height: 1),
                        const KV('Jenis', 'QRIS stiker (statis)'),
                      ],
                      const Divider(color: C.line, height: 1),
                      KV(
                        'No. referensi',
                        payment.paymentId.length > 10
                            ? payment.paymentId.substring(payment.paymentId.length - 10)
                            : payment.paymentId,
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                const Row(
                  children: [
                    Icon(Icons.info_outline, size: 18, color: C.muted),
                    SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'Dana masuk ke rekening outlet sesuai jadwal pencairan Midtrans.',
                        style: TextStyle(color: C.muted),
                      ),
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
                    flex: 3,
                    child: OutlineBtn(
                      label: 'Ulangi',
                      icon: Icons.replay,
                      onPressed: () => Native.testSound(payment.amount),
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 5,
                    child: PrimaryButton(label: 'Transaksi baru', onPressed: () => Navigator.of(context).pop(true)),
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

/// Same spelling as the native announcer (Terbilang.kt).
String terbilang(int n) {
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
