import 'package:flutter/material.dart';

import '../core/api.dart';
import 'theme.dart';

/// White rounded card with a light border, as in the mockups.
class Panel extends StatelessWidget {
  const Panel({super.key, required this.child, this.padding = const EdgeInsets.all(16), this.color});
  final Widget child;
  final EdgeInsets padding;
  final Color? color;

  @override
  Widget build(BuildContext context) => Container(
    padding: padding,
    decoration: BoxDecoration(
      color: color ?? Colors.white,
      borderRadius: BorderRadius.circular(16),
      border: Border.all(color: C.line),
    ),
    child: child,
  );
}

class PrimaryButton extends StatelessWidget {
  const PrimaryButton({super.key, required this.label, this.onPressed, this.icon, this.busy = false});
  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final bool busy;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 52,
    child: FilledButton(
      style: FilledButton.styleFrom(
        backgroundColor: C.blue,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
      ),
      onPressed: busy ? null : onPressed,
      child: busy
          ? const SizedBox(
              width: 22,
              height: 22,
              child: CircularProgressIndicator(strokeWidth: 2.5, color: Colors.white),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (icon != null) ...[Icon(icon, size: 22), const SizedBox(width: 10)],
                Text(label),
              ],
            ),
    ),
  );
}

class OutlineBtn extends StatelessWidget {
  const OutlineBtn({super.key, required this.label, this.onPressed, this.icon, this.color = C.ink, this.fill});
  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final Color color;
  final Color? fill;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 52,
    child: OutlinedButton(
      style: OutlinedButton.styleFrom(
        foregroundColor: color,
        backgroundColor: fill ?? Colors.white,
        side: BorderSide(color: color == C.ink ? C.line : color, width: color == C.ink ? 1 : 1.5),
        padding: const EdgeInsets.symmetric(horizontal: 12),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
      ),
      onPressed: onPressed,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[Icon(icon, size: 20), const SizedBox(width: 8)],
          Text(label),
        ],
      ),
    ),
  );
}

/// 3x4 number pad. Keys: digits, "000" (optional) and backspace.
class Keypad extends StatelessWidget {
  const Keypad({super.key, required this.onKey, this.thousands = true, this.keyHeight = 60});
  final void Function(String key) onKey;
  final bool thousands;
  final double keyHeight;

  @override
  Widget build(BuildContext context) {
    const rows = [
      ['1', '2', '3'],
      ['4', '5', '6'],
      ['7', '8', '9'],
    ];
    Widget key(String k) => Expanded(
      child: Padding(
        padding: const EdgeInsets.all(5),
        child: SizedBox(
          height: keyHeight,
          child: k.isEmpty
              ? const SizedBox()
              : OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    backgroundColor: Colors.white,
                    foregroundColor: C.ink,
                    side: const BorderSide(color: C.line),
                    shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  ),
                  onPressed: () => onKey(k),
                  child: k == '<'
                      ? const Icon(Icons.backspace_outlined, size: 24)
                      : Text(
                          k,
                          style: TextStyle(fontSize: k == '000' ? 20 : 26, fontWeight: FontWeight.w600),
                        ),
                ),
        ),
      ),
    );
    return Column(
      children: [
        for (final r in rows) Row(children: r.map(key).toList()),
        Row(children: [key(thousands ? '000' : ''), key('0'), key('<')]),
      ],
    );
  }
}

/// Applies a keypad key to a rupiah amount, capped at 10 million.
int applyKey(int amount, String k, {int max = 10000000}) {
  if (k == '<') return amount ~/ 10;
  final next = int.parse('$amount$k');
  return next > max ? amount : next;
}

void showError(BuildContext context, Object e) {
  final msg = e is ApiError ? _friendly(e) : '$e';
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(msg), behavior: SnackBarBehavior.floating));
}

String _friendly(ApiError e) {
  switch (e.code) {
    case 'offline':
      return 'Tidak ada koneksi internet. Coba lagi.';
    case 'invalid_pin':
      return 'PIN salah.';
    case 'invalid_login':
      return 'Email atau password salah.';
    case 'login_locked':
      return 'Terlalu banyak percobaan salah. Tunggu 5 menit.';
    case 'no_outlet':
      return 'Akun ini belum ditugaskan ke outlet. Hubungi pemilik.';
    case 'pin_locked':
      return 'Terlalu banyak PIN salah. Tunggu 5 menit.';
    case 'no_open_shift':
      return 'Buka shift dulu.';
    case 'dynamic_qris_unavailable':
      return 'QRIS dinamis belum tersedia. Pakai QRIS stiker atau tunai.';
    case 'not_found':
      return 'Data tidak ditemukan.';
  }
  if (e.message.contains('pairing code')) {
    return 'Kode salah, sudah dipakai, atau kedaluwarsa. Minta kode baru di portal.';
  }
  if (e.status >= 500) return 'Server sedang bermasalah. Coba lagi sebentar. (${e.requestId})';
  return e.message;
}

class SectionLabel extends StatelessWidget {
  const SectionLabel(this.text, {super.key});
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(4, 20, 4, 10),
    child: Text(
      text.toUpperCase(),
      style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700, color: C.muted, letterSpacing: .6),
    ),
  );
}

class KV extends StatelessWidget {
  const KV(this.k, this.v, {super.key, this.bold = false, this.color});
  final String k, v;
  final bool bold;
  final Color? color;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 9),
    child: Row(
      children: [
        Expanded(
          child: Text(
            k,
            style: TextStyle(fontSize: 15, color: bold ? C.ink : C.muted, fontWeight: bold ? FontWeight.w700 : null),
          ),
        ),
        Text(
          v,
          style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: color ?? C.ink),
        ),
      ],
    ),
  );
}

/// Asks before logging the cashier out; the phone keeps announcing.
Future<void> confirmSignOut(BuildContext context, Future<void> Function() signOut, String? name) async {
  final ok = await showDialog<bool>(
    context: context,
    builder: (c) => AlertDialog(
      title: Text('Keluar${name == null ? '' : ' dari akun $name'}?'),
      content: const Text(
        'Shift tetap terbuka dan HP tetap mengumumkan pembayaran. Kasir berikutnya masuk dengan email dan password sendiri.',
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
        FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Keluar')),
      ],
    ),
  );
  if (ok == true) await signOut();
}
