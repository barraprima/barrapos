import 'dart:math';

import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'close_shift_screen.dart';
import 'home_shell.dart';

const pettyCategories = [
  ('supplies', 'Belanja bahan'),
  ('operations', 'Operasional'),
  ('owner_drop', 'Setor ke pemilik'),
  ('float_topup', 'Tambah modal'),
  ('other', 'Lainnya'),
];

String pettyLabel(String c) => pettyCategories.firstWhere((x) => x.$1 == c, orElse: () => (c, c)).$2;

/// Shift: the drawer, kas kecil and closing.
class ShiftTab extends StatefulWidget {
  const ShiftTab({super.key, required this.session});
  final Session session;
  @override
  State<ShiftTab> createState() => _ShiftTabState();
}

class _ShiftTabState extends State<ShiftTab> {
  List<Map<String, dynamic>> moves = [];

  @override
  void initState() {
    super.initState();
    loadMoves();
  }

  Future<void> loadMoves() async {
    try {
      final r = await widget.session.call(() => widget.session.api.get('/petty-cash'));
      if (mounted) setState(() => moves = (r['items'] as List? ?? []).cast<Map<String, dynamic>>());
    } catch (_) {}
  }

  Future<void> refresh() async {
    await widget.session.refreshShift();
    await loadMoves();
  }

  Future<void> addMove(String direction) async {
    final ok = await showPettySheet(context, widget.session, direction);
    if (ok == true) await refresh();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) {
        final sh = s.shift ?? {};
        final opened = sh['opened_at'] != null ? DateTime.parse('${sh['opened_at']}') : null;
        num n(String k) => sh[k] as num? ?? 0;
        return Scaffold(
          appBar: homeBar(
            context,
            s,
            title: 'Shift${opened == null ? '' : ' · dibuka ${hm(opened)}'}',
          ),
          body: RefreshIndicator(
            onRefresh: refresh,
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                Panel(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('Seharusnya ada di laci', style: context.caption),
                      const SizedBox(height: 6),
                      Amount(n('expected_cash')),
                      const SizedBox(height: 12),
                      const Divider(),
                      KV('Modal awal', rupiah(n('opening_cash'))),
                      KV('Penjualan tunai', rupiah(n('cash_sales'))),
                      KV('Kas masuk', rupiah(n('petty_in'))),
                      KV('Kas keluar', '−${rupiah(n('petty_out'))}'),
                    ],
                  ),
                ),
                const SizedBox(height: 8),
                Text('QRIS masuk langsung ke rekening, tidak ke laci.', style: context.caption),
                const SectionLabel('Kas kecil'),
                Row(
                  children: [
                    Expanded(
                      child: OutlineBtn(label: 'Kas keluar', icon: Icons.north_east, onPressed: () => addMove('out')),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: OutlineBtn(label: 'Kas masuk', icon: Icons.south_west, onPressed: () => addMove('in')),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                if (moves.isNotEmpty)
                  Panel(
                    padding: EdgeInsets.zero,
                    child: Column(
                      children: [
                        for (final (i, m) in moves.indexed) ...[
                          if (i > 0) const Divider(),
                          ListTile(
                            title: Text(pettyLabel('${m['category']}'), style: T.strong),
                            subtitle: Text(
                              [hm(DateTime.parse('${m['occurred_at']}')), '${m['note'] ?? ''}']
                                  .where((x) => x.isNotEmpty)
                                  .join(' · '),
                              style: context.caption,
                            ),
                            trailing: Text(
                              '${m['direction'] == 'out' ? '−' : '+'}${rupiah(m['amount'] as num)}',
                              style: T.strong.copyWith(
                                color: m['direction'] == 'out' ? context.palette.problem : context.palette.paid,
                                fontFeatures: tnum,
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  )
                else
                  Text('Belum ada kas kecil di shift ini. Contoh: beli es batu, gas, tukar uang kecil.', style: context.caption),
                const SizedBox(height: 28),
                PrimaryButton(
                  label: 'Tutup shift',
                  onPressed: () async {
                    await refresh();
                    if (!context.mounted || s.shift == null) return;
                    await Navigator.of(context).push(
                      MaterialPageRoute(builder: (_) => CloseShiftScreen(session: s, moves: moves)),
                    );
                  },
                ),
                const SizedBox(height: 8),
                Text(
                  'Ganti kasir tidak menutup shift. Uang di laci tetap tercatat di shift ini.',
                  textAlign: TextAlign.center,
                  style: context.caption,
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

/// Kas keluar / Kas masuk: amount, category, note.
Future<bool?> showPettySheet(BuildContext context, Session s, String direction) => showSheet<bool>(
  context,
  title: direction == 'out' ? 'Kas keluar' : 'Kas masuk',
  builder: (c) => _PettyForm(session: s, direction: direction),
);

class _PettyForm extends StatefulWidget {
  const _PettyForm({required this.session, required this.direction});
  final Session session;
  final String direction;
  @override
  State<_PettyForm> createState() => _PettyFormState();
}

class _PettyFormState extends State<_PettyForm> {
  int amount = 0;
  late String category = widget.direction == 'out' ? 'supplies' : 'float_topup';
  final note = TextEditingController();
  bool busy = false;
  final crid = '${DateTime.now().microsecondsSinceEpoch}-${Random().nextInt(1 << 32)}';

  Future<void> save() async {
    setState(() => busy = true);
    try {
      await widget.session.call(
        () => widget.session.api.post('/petty-cash', {
          'direction': widget.direction,
          'amount': amount,
          'category': category,
          'note': note.text.trim(),
          'client_request_id': crid,
        }),
      );
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cats = widget.direction == 'out'
        ? pettyCategories.where((c) => c.$1 != 'float_topup')
        : pettyCategories.where((c) => c.$1 == 'float_topup' || c.$1 == 'other');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Amount(amount),
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final (k, label) in cats)
              ChoiceChip(
                label: Text(label),
                selected: category == k,
                showCheckmark: false,
                selectedColor: context.accentSoft,
                side: BorderSide(color: category == k ? context.accent : context.palette.line),
                labelStyle: TextStyle(color: category == k ? context.accentDeep : context.palette.muted, fontWeight: FontWeight.w600),
                onSelected: (_) => setState(() => category = k),
              ),
          ],
        ),
        const SizedBox(height: 12),
        TextField(
          controller: note,
          maxLength: 200,
          decoration: const InputDecoration(hintText: 'Catatan, mis. es batu 2 kantong', counterText: ''),
        ),
        const SizedBox(height: 8),
        Keypad(keyHeight: 52, onKey: (k) => setState(() => amount = applyKey(amount, k))),
        const SizedBox(height: 8),
        PrimaryButton(label: 'Simpan', busy: busy, onPressed: amount > 0 ? save : null),
      ],
    );
  }
}
