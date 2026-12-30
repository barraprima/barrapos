import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/api.dart';
import '../core/format.dart';
import 'theme.dart';

/// Rounded card using the active theme surface and border.
class Panel extends StatelessWidget {
  const Panel({super.key, required this.child, this.padding = const EdgeInsets.all(16), this.color});
  final Widget child;
  final EdgeInsets padding;
  final Color? color;

  @override
  Widget build(BuildContext context) => Container(
    padding: padding,
    decoration: BoxDecoration(
      color: color ?? context.palette.surface,
      borderRadius: BorderRadius.circular(14),
      border: Border.all(color: context.palette.line),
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
    height: 56,
    child: FilledButton(
      style: FilledButton.styleFrom(
        backgroundColor: context.accent,
        disabledBackgroundColor: context.palette.field,
        disabledForegroundColor: context.palette.faint,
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
  const OutlineBtn({super.key, required this.label, this.onPressed, this.icon, this.color, this.fill});
  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final Color? color;
  final Color? fill;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 56,
    child: OutlinedButton(
      style: OutlinedButton.styleFrom(
        foregroundColor: color ?? context.palette.ink,
        backgroundColor: fill ?? context.palette.surface,
        side: BorderSide(color: color ?? context.palette.line, width: color == null ? 1 : 1.5),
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
              : TextButton(
                  style: TextButton.styleFrom(
                    backgroundColor: context.palette.field,
                    foregroundColor: context.palette.ink,
                    shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  ),
                  onPressed: () {
                    HapticFeedback.lightImpact();
                    onKey(k);
                  },
                  child: k == '<'
                      ? const Icon(Icons.backspace_outlined, size: 24)
                      : Text(
                          k,
                          style: TextStyle(fontFamily: display, fontSize: k == '000' ? 20 : 26, fontWeight: FontWeight.w700),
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
    ..showSnackBar(SnackBar(content: Text(msg)));
}

void toast(BuildContext context, String msg) {
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(msg), duration: const Duration(seconds: 3)));
}

/// "Rp" at 60 % size before a large amount: the amount is the hero.
class Amount extends StatelessWidget {
  const Amount(this.value, {super.key, this.style = T.amountL, this.color});
  final num value;
  final TextStyle style;
  final Color? color;
  @override
  Widget build(BuildContext context) {
    final st = style.copyWith(color: color ?? style.color, fontFeatures: tnum);
    return Text.rich(
      TextSpan(
        children: [
          TextSpan(
            text: 'Rp ',
            style: st.copyWith(fontSize: (st.fontSize ?? 32) * .6, fontWeight: FontWeight.w500),
          ),
          TextSpan(text: rupiah(value, symbol: false), style: st),
        ],
      ),
    );
  }
}

/// Lunas / Menunggu / Batal / Ditolak.
class StatusPill extends StatelessWidget {
  const StatusPill(this.status, {super.key});
  final String status;
  @override
  Widget build(BuildContext context) {
    final (label, fg, bg) = switch (status) {
      'paid' || 'lunas' => ('Lunas', context.palette.paid, context.palette.paidSoft),
      'awaiting_payment' || 'pending' || 'open' => ('Menunggu', context.palette.wait, context.palette.waitSoft),
      'cancelled' || 'expired' => ('Batal', context.palette.muted, context.palette.field),
      'failed' || 'refused' => ('Ditolak', context.palette.problem, context.palette.problemSoft),
      _ => (status, context.palette.muted, context.palette.field),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(999)),
      child: Text(label, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: fg)),
    );
  }
}

String initials(String name) {
  final parts = name.trim().split(RegExp(r'\s+')).where((p) => p.isNotEmpty).toList();
  if (parts.isEmpty) return '?';
  if (parts.length == 1) return parts[0].substring(0, 1).toUpperCase();
  return (parts[0][0] + parts[1][0]).toUpperCase();
}

class Avatar extends StatelessWidget {
  const Avatar(this.name, {super.key, this.size = 36});
  final String name;
  final double size;
  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(color: context.accentSoft, shape: BoxShape.circle),
    child: Text(
      initials(name),
      style: TextStyle(fontFamily: display, fontSize: size * .38, fontWeight: FontWeight.w700, color: context.accentDeep),
    ),
  );
}

/// Segmented control, e.g. Menu | Nominal.
class Segmented extends StatelessWidget {
  const Segmented({super.key, required this.options, required this.value, required this.onChanged});
  final List<(String, String)> options; // (value, label)
  final String value;
  final ValueChanged<String> onChanged;
  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(4),
    decoration: BoxDecoration(color: context.palette.field, borderRadius: BorderRadius.circular(12)),
    child: Row(
      children: [
        for (final (v, label) in options)
          Expanded(
            child: GestureDetector(
              onTap: () => onChanged(v),
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 200),
                curve: Curves.easeOut,
                height: 40,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: v == value ? context.palette.surface : Colors.transparent,
                  borderRadius: BorderRadius.circular(9),
                  boxShadow: v == value
                      ? const [BoxShadow(color: Color(0x1417181C), blurRadius: 6, offset: Offset(0, 2))]
                      : null,
                ),
                child: Text(
                  label,
                  style: TextStyle(fontWeight: FontWeight.w600, color: v == value ? context.palette.ink : context.palette.muted),
                ),
              ),
            ),
          ),
      ],
    ),
  );
}

/// A bottom sheet with a title (Heading) and the content below.
Future<R?> showSheet<R>(BuildContext context, {required String title, required Widget Function(BuildContext) builder}) =>
    showModalBottomSheet<R>(
      context: context,
      isScrollControlled: true,
      builder: (c) => Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.of(c).viewInsets.bottom),
        child: SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(title, style: T.title),
                const SizedBox(height: 16),
                builder(c),
              ],
            ),
          ),
        ),
      ),
    );

String _friendly(ApiError e) {
  switch (e.code) {
    case 'shared_account':
      return 'Akun dipakai di usaha lain. Pemilik akun harus mengubah nama dan PIN sendiri.';
    case 'forbidden':
      return 'Akun ini tidak memiliki akses ke outlet tersebut.';
    case 'stock_changed':
      return 'Stok berubah. Buka kembali produk dan periksa jumlahnya.';
    case 'insufficient_stock':
      return e.message;
    case 'offline':
      return 'Tidak ada koneksi internet. Coba lagi.';
    case 'invalid_pin':
      return 'PIN salah.';
    case 'no_pin':
      return 'Belum punya PIN. Masuk dengan email dan password.';
    case 'table_busy':
      return 'Meja ini masih punya tagihan terbuka.';
    case 'plan_required':
      return 'Fitur ini butuh BarraPOS Pro.';
    case 'item_unavailable':
      return 'Ada menu yang sudah tidak tersedia. Muat ulang menu.';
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
      return 'QRIS untuk usaha ini belum aktif. Tim BarraPOS sedang menyiapkannya. Sementara itu terima tunai.';
    case 'not_found':
      return 'Data tidak ditemukan.';
  }
  if (e.message.contains('password is required for a new account')) return 'Isi password awal untuk akun baru.';
  if (e.message.contains('already a member')) return 'Akun sudah terdaftar. Ubah penugasan lewat daftar kasir.';
  if (e.message.contains('pairing code')) {
    return 'Kode salah, sudah dipakai, atau kedaluwarsa. Minta kode baru.';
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
      style: context.sectionLabel,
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
            style: TextStyle(fontSize: 15, color: bold ? context.palette.ink : context.palette.muted, fontWeight: bold ? FontWeight.w700 : null),
          ),
        ),
        Text(
          v,
          style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: color ?? context.palette.ink),
        ),
      ],
    ),
  );
}
