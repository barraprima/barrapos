import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'close_shift_screen.dart';

/// Shift: what is in the drawer now, and the way to close the shift.
class ShiftTab extends StatefulWidget {
  const ShiftTab({super.key, required this.session});
  final Session session;
  @override
  State<ShiftTab> createState() => _ShiftTabState();
}

class _ShiftTabState extends State<ShiftTab> {
  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) {
        final sh = s.shift ?? {};
        final opened = sh['opened_at'] != null ? DateTime.parse('${sh['opened_at']}') : null;
        return Scaffold(
          appBar: AppBar(
            toolbarHeight: 72,
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text('Shift'),
                Text(
                  '${sh['member_name'] ?? s.staffName ?? ''}${opened == null ? '' : ' · dibuka ${hm(opened)}'}',
                  style: const TextStyle(fontSize: 15, color: C.muted, fontWeight: FontWeight.w400),
                ),
              ],
            ),
          ),
          body: RefreshIndicator(
            onRefresh: s.refreshShift,
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                const SectionLabel('Uang tunai di laci'),
                Panel(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                  child: Column(
                    children: [
                      KV('Modal awal', rupiah(sh['opening_cash'] as num? ?? 0)),
                      KV('Penjualan tunai', rupiah(sh['cash_sales'] as num? ?? 0)),
                      const Divider(color: C.line, height: 1),
                      KV('Seharusnya ada', rupiah(sh['expected_cash'] as num? ?? 0), bold: true),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                const Text(
                  'QRIS masuk langsung ke rekening, tidak ke laci. Lihat tab Transaksi.',
                  style: TextStyle(color: C.muted),
                ),
                const SizedBox(height: 28),
                PrimaryButton(
                  label: 'Tutup shift',
                  onPressed: () async {
                    await s.refreshShift();
                    if (!context.mounted || s.shift == null) return;
                    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => CloseShiftScreen(session: s)));
                  },
                ),
                const SizedBox(height: 12),
                OutlineBtn(
                  label: 'Keluar (ganti kasir)',
                  onPressed: () => confirmSignOut(context, s.signOut, s.staffName),
                ),
                const SizedBox(height: 8),
                const Text(
                  'Ganti kasir tidak menutup shift. Uang di laci tetap tercatat di shift ini.',
                  textAlign: TextAlign.center,
                  style: TextStyle(color: C.muted, fontSize: 13),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}
