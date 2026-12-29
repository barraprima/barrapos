import 'package:flutter/material.dart';

import '../core/api.dart';
import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Tutup shift: count the drawer; a difference needs a reason.
class CloseShiftScreen extends StatefulWidget {
  const CloseShiftScreen({super.key, required this.session, this.moves = const []});
  final Session session;

  /// Kas kecil of this shift, listed on its own.
  final List<Map<String, dynamic>> moves;
  @override
  State<CloseShiftScreen> createState() => _CloseShiftScreenState();
}

class _CloseShiftScreenState extends State<CloseShiftScreen> {
  int? counted;
  String? reason;
  final other = TextEditingController();
  int qrisTotal = 0, qrisCount = 0;
  bool busy = false;

  static const reasons = ['Kembalian salah', 'Penjualan tunai belum dicatat', 'Uang diambil untuk belanja', 'Lainnya'];

  Map<String, dynamic> get sh => widget.session.shift ?? {};
  int get expected => (sh['expected_cash'] as num? ?? 0).toInt();
  int get variance => (counted ?? expected) - expected;

  @override
  void initState() {
    super.initState();
    loadQris();
  }

  Future<void> loadQris() async {
    try {
      final r = await widget.session.api.get('/feed?since=${Uri.encodeQueryComponent('${sh['opened_at']}')}');
      final q = (r['entries'] as List? ?? [])
          .cast<Map<String, dynamic>>()
          // Dynamic QRIS of this shift, plus sticker (static) QRIS at the
          // outlet since it opened: static payments belong to no shift.
          .where((e) => e['shift_id'] == sh['id'] ? '${e['method']}'.startsWith('qris') : e['method'] == 'qris_static')
          .toList();
      if (mounted) {
        setState(() {
          qrisCount = q.length;
          qrisTotal = q.fold(0, (a, e) => a + (e['amount'] as num).toInt());
        });
      }
    } catch (_) {}
  }

  Future<void> enterCount() async {
    var v = counted ?? 0;
    final r = await showModalBottomSheet<int>(
      context: context,
      backgroundColor: context.palette.surface,
      isScrollControlled: true,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('Uang yang dihitung', style: context.caption),
              Amount(v),
              const SizedBox(height: 8),
              Keypad(keyHeight: 52, onKey: (k) => set(() => v = applyKey(v, k, max: 1000000000))),
              const SizedBox(height: 8),
              SizedBox(
                width: double.infinity,
                child: PrimaryButton(label: 'Selesai', onPressed: () => Navigator.pop(c, v)),
              ),
            ],
          ),
        ),
      ),
    );
    if (r != null) setState(() => counted = r);
  }

  Future<void> close() async {
    final why = reason == 'Lainnya' ? other.text.trim() : (reason ?? '');
    if (variance != 0 && why.isEmpty) return showError(context, 'Pilih alasan selisih');
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Tutup shift?'),
        content: Text('Uang dihitung ${rupiah(counted!)}. Shift tidak bisa dibuka lagi.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Tutup shift')),
        ],
      ),
    );
    if (ok != true) return;
    await submit(why, force: false);
  }

  Future<void> submit(String why, {required bool force}) async {
    setState(() => busy = true);
    try {
      await widget.session.closeShift(counted!, variance == 0 ? '' : why, force: force);
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    } on ApiError catch (e) {
      if (!mounted) return;
      if (e.code != 'open_bills') return showError(context, e);
      final manages = widget.session.manages;
      final again = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: const Text('Masih ada tagihan belum dibayar'),
          content: Text(
            manages
                ? 'Selesaikan tagihan di tab Pesanan, atau tutup shift sekarang dan tagihan tetap terbuka untuk shift berikutnya.'
                : 'Selesaikan tagihan di tab Pesanan dulu, atau minta pemilik/manajer menutup shift.',
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Kembali')),
            if (manages) FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Tutup tetap')),
          ],
        ),
      );
      if (again == true && mounted) {
        setState(() => busy = false);
        return submit(why, force: true);
      }
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final opened = sh['opened_at'] != null ? hm(DateTime.parse('${sh['opened_at']}')) : '';
    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Tutup shift'),
            Text(
              '${sh['member_name'] ?? ''} · $opened – ${hm(DateTime.now())}',
              style: TextStyle(fontSize: 14, color: context.palette.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
      ),
      body: SafeArea(
        child: Column(
          children: [
            Expanded(
              child: ListView(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                children: [
                  const SectionLabel('Uang tunai di laci'),
                  Panel(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                    child: Column(
                      children: [
                        KV('Modal awal', rupiah(sh['opening_cash'] as num? ?? 0)),
                        KV('Penjualan tunai', rupiah(sh['cash_sales'] as num? ?? 0)),
                        KV('Kas masuk', rupiah(sh['petty_in'] as num? ?? 0)),
                        KV('Kas keluar', '−${rupiah(sh['petty_out'] as num? ?? 0)}'),
                        Divider(color: context.palette.line, height: 1),
                        KV('Seharusnya ada', rupiah(expected), bold: true),
                      ],
                    ),
                  ),
                  const SizedBox(height: 16),
                  const Text('Uang yang dihitung', style: TextStyle(fontWeight: FontWeight.w600)),
                  const SizedBox(height: 8),
                  InkWell(
                    onTap: enterCount,
                    borderRadius: BorderRadius.circular(12),
                    child: Container(
                      padding: const EdgeInsets.all(16),
                      decoration: BoxDecoration(
                        color: context.palette.surface,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: counted == null ? context.palette.line : context.accent, width: 2),
                      ),
                      child: Text(
                        counted == null ? 'Ketuk untuk isi' : rupiah(counted!),
                        style: TextStyle(
                          fontSize: 24,
                          fontWeight: FontWeight.w800,
                          color: counted == null ? context.palette.faint : context.palette.ink,
                        ),
                      ),
                    ),
                  ),
                  if (counted != null && variance != 0) ...[
                    const SizedBox(height: 12),
                    Container(
                      padding: const EdgeInsets.all(14),
                      decoration: BoxDecoration(
                        color: context.palette.problemSoft,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: const Color(0xFFFECACA)),
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Expanded(
                                child: Text(
                                  'Selisih',
                                  style: TextStyle(color: context.palette.problem, fontWeight: FontWeight.w700, fontSize: 17),
                                ),
                              ),
                              Text(
                                '${variance > 0 ? '+' : ''}${rupiah(variance)}',
                                style: TextStyle(color: context.palette.problem, fontWeight: FontWeight.w800, fontSize: 18),
                              ),
                            ],
                          ),
                          const SizedBox(height: 6),
                          Text('Alasan selisih (wajib)', style: TextStyle(color: context.palette.problem)),
                          const SizedBox(height: 6),
                          DropdownButtonFormField<String>(
                            initialValue: reason,
                            hint: const Text('Pilih alasan'),
                            decoration: InputDecoration(fillColor: context.palette.surface),
                            items: [for (final r in reasons) DropdownMenuItem(value: r, child: Text(r))],
                            onChanged: (v) => setState(() => reason = v),
                          ),
                          if (reason == 'Lainnya') ...[
                            const SizedBox(height: 8),
                            TextField(
                              controller: other,
                              maxLength: 200,
                              decoration: InputDecoration(fillColor: context.palette.surface, hintText: 'Tulis alasannya'),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ],
                  const SectionLabel('QRIS (langsung ke rekening)'),
                  Panel(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                    child: KV('Lunas ($qrisCount transaksi)', rupiah(qrisTotal)),
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                children: [
                  SizedBox(
                    width: double.infinity,
                    child: PrimaryButton(label: 'Tutup shift', busy: busy, onPressed: counted == null ? null : close),
                  ),
                  const SizedBox(height: 8),
                  Text('Laporan shift masuk ke portal pemilik.', style: TextStyle(color: context.palette.muted)),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
