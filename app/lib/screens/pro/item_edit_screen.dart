import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// An option the cashier can pick, e.g. "Es" or "Extra shot +5.000".
class _OptionForm {
  _OptionForm([String name = '', int delta = 0, this.id])
    : name = TextEditingController(text: name),
      delta = TextEditingController(text: delta == 0 ? '' : '$delta');
  final String? id;
  final TextEditingController name, delta;
  int get deltaValue => int.tryParse(delta.text.replaceAll('.', '')) ?? 0;
}

/// A group of options, e.g. "Suhu" (required, pick one) or "Tambahan".
class _GroupForm {
  _GroupForm({String name = '', this.required = false, this.multiple = false, List<_OptionForm>? options})
    : name = TextEditingController(text: name),
      options = options ?? [_OptionForm(), _OptionForm()];
  final TextEditingController name;
  bool required, multiple;
  final List<_OptionForm> options;
}

/// Add or edit a product: name, category, price, options, and this
/// outlet's own price.
class ItemEditScreen extends StatefulWidget {
  const ItemEditScreen({super.key, required this.session, required this.categories, this.item});
  final Session session;
  final List<Map<String, dynamic>> categories;
  final Map<String, dynamic>? item;
  @override
  State<ItemEditScreen> createState() => _ItemEditScreenState();
}

class _ItemEditScreenState extends State<ItemEditScreen> {
  late final it = widget.item;
  late final name = TextEditingController(text: '${it?['name'] ?? ''}');
  late final description = TextEditingController(text: '${it?['description'] ?? ''}');
  late final price = TextEditingController(text: it == null ? '' : '${it!['base_price'] ?? it!['price']}');
  late final outletPrice = TextEditingController(text: it?['outlet_price'] == null ? '' : '${it!['outlet_price']}');
  late String category = '${it?['category_id'] ?? ''}';
  late final groups = <_GroupForm>[
    for (final g in (it?['option_groups'] as List? ?? []))
      _GroupForm(
        name: '${g['name']}',
        required: (g['min_select'] as num? ?? 0) > 0,
        multiple: (g['max_select'] as num? ?? 1) > 1,
        options: [
          for (final o in (g['options'] as List? ?? []))
            _OptionForm('${o['name']}', (o['price_delta'] as num? ?? 0).toInt(), o['id']),
        ],
      ),
  ];
  bool busy = false;

  Session get s => widget.session;
  String get outletId => '${s.me['outlet_id']}';
  bool get admin => s.role == 'owner' || s.role == 'admin';

  /// Managers may only edit items of their own outlet.
  bool get canEditItem => admin || it == null || (it!['outlet_id'] ?? '') == outletId;

  static int? amount(String v) => v.trim().isEmpty ? null : int.tryParse(v.replaceAll('.', '').trim());

  Future<void> save() async {
    final base = amount(price.text);
    if (name.text.trim().isEmpty || base == null) return showError(context, 'Isi nama dan harga.');
    final optionGroups = <Map<String, dynamic>>[];
    for (final g in groups) {
      final opts = g.options.where((o) => o.name.text.trim().isNotEmpty).toList();
      if (g.name.text.trim().isEmpty || opts.isEmpty) {
        return showError(context, 'Setiap pilihan perlu nama dan minimal satu opsi.');
      }
      optionGroups.add({
        'name': g.name.text.trim(),
        'min_select': g.required ? 1 : 0,
        'max_select': g.multiple ? opts.length : 1,
        'options': [
          for (final o in opts) {if (o.id != null) 'id': o.id, 'name': o.name.text.trim(), 'price_delta': o.deltaValue},
        ],
      });
    }
    setState(() => busy = true);
    try {
      var id = '${it?['id'] ?? ''}';
      if (canEditItem) {
        final body = {
          'name': name.text.trim(),
          'description': description.text.trim(),
          'category_id': category,
          'base_price': base,
          'sort': it?['sort'] ?? 0,
          'option_groups': optionGroups,
        };
        if (id.isEmpty) {
          // Managers create items for their outlet only.
          final r = await s.call(() => s.api.post('/manage/items', {...body, if (!admin) 'outlet_id': outletId}));
          id = '${r['id']}';
        } else {
          await s.call(() => s.api.put('/manage/items/$id', body));
        }
      }
      final op = amount(outletPrice.text);
      if (op != it?['outlet_price'] || it == null && op != null) {
        await s.call(
          () => s.api.put('/manage/items/$id/outlets/$outletId', {
            'price': op,
            'hidden': it?['hidden'] == true,
            'available': it?['available'] != false,
          }),
        );
      }
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> archive() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Hapus ${it!['name']}?'),
        content: const Text('Produk hilang dari menu. Riwayat pesanan tetap tersimpan.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: context.palette.problem),
            onPressed: () => Navigator.pop(c, true),
            child: const Text('Hapus'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await s.call(() => s.api.send('DELETE', '/manage/items/${it!['id']}'));
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Widget label(String t) => Padding(
    padding: const EdgeInsets.only(top: 16, bottom: 8),
    child: Text(t, style: T.strong),
  );

  @override
  Widget build(BuildContext context) {
    final digits = [FilteringTextInputFormatter.digitsOnly];
    return Scaffold(
      appBar: AppBar(
        title: Text(it == null ? 'Produk baru' : 'Ubah produk'),
        actions: [
          if (it != null && canEditItem) IconButton(onPressed: archive, icon: const Icon(Icons.delete_outline)),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 120),
        children: [
          if (!canEditItem)
            Padding(
              padding: EdgeInsets.only(top: 8),
              child: Text(
                'Produk ini milik semua outlet; hanya pemilik atau admin yang bisa mengubahnya. Anda bisa mengatur harga khusus dan stok untuk outlet ini.',
                style: context.caption,
              ),
            ),
          label('Nama'),
          TextField(
            controller: name,
            enabled: canEditItem,
            textCapitalization: TextCapitalization.sentences,
            decoration: const InputDecoration(hintText: 'Kopi Susu Gula Aren'),
          ),
          label('Kategori'),
          DropdownButtonFormField<String>(
            initialValue: widget.categories.any((c) => c['id'] == category) ? category : '',
            items: [
              const DropdownMenuItem(value: '', child: Text('Tanpa kategori')),
              for (final c in widget.categories) DropdownMenuItem(value: '${c['id']}', child: Text('${c['name']}')),
            ],
            onChanged: canEditItem ? (v) => setState(() => category = v ?? '') : null,
          ),
          label('Harga'),
          TextField(
            controller: price,
            enabled: canEditItem,
            keyboardType: TextInputType.number,
            inputFormatters: digits,
            decoration: const InputDecoration(prefixText: 'Rp ', hintText: '22000'),
          ),
          label('Harga khusus outlet ini (opsional)'),
          TextField(
            controller: outletPrice,
            keyboardType: TextInputType.number,
            inputFormatters: digits,
            decoration: const InputDecoration(prefixText: 'Rp ', hintText: 'Kosong = sama dengan harga'),
          ),
          label('Deskripsi (opsional)'),
          TextField(controller: description, enabled: canEditItem, maxLines: 2),
          if (canEditItem) ...[
            const SectionLabel('Pilihan'),
            Text(
              'Contoh: Suhu (Es, Panas) wajib pilih satu; Tambahan (Extra shot +5.000) boleh lebih dari satu.',
              style: context.caption,
            ),
            const SizedBox(height: 8),
            for (final g in groups) _groupCard(g),
            OutlineBtn(
              label: 'Tambah pilihan',
              icon: Icons.add,
              onPressed: () => setState(() => groups.add(_GroupForm())),
            ),
          ],
        ],
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: PrimaryButton(label: 'Simpan', busy: busy, onPressed: save),
        ),
      ),
    );
  }

  Widget _groupCard(_GroupForm g) => Padding(
    padding: const EdgeInsets.only(bottom: 12),
    child: Panel(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: g.name,
                  decoration: const InputDecoration(hintText: 'Nama pilihan, mis. Suhu'),
                ),
              ),
              IconButton(icon: const Icon(Icons.close), onPressed: () => setState(() => groups.remove(g))),
            ],
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('Wajib dipilih', style: T.body),
            value: g.required,
            onChanged: (v) => setState(() => g.required = v),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('Boleh pilih lebih dari satu', style: T.body),
            value: g.multiple,
            onChanged: (v) => setState(() => g.multiple = v),
          ),
          for (final o in g.options)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Row(
                children: [
                  Expanded(
                    flex: 3,
                    child: TextField(
                      controller: o.name,
                      decoration: const InputDecoration(hintText: 'Opsi'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    flex: 2,
                    child: TextField(
                      controller: o.delta,
                      keyboardType: TextInputType.number,
                      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                      decoration: const InputDecoration(prefixText: '+Rp ', hintText: '0'),
                    ),
                  ),
                  IconButton(
                    icon: Icon(Icons.remove_circle_outline, color: context.palette.faint),
                    onPressed: g.options.length <= 1 ? null : () => setState(() => g.options.remove(o)),
                  ),
                ],
              ),
            ),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: () => setState(() => g.options.add(_OptionForm())),
              icon: const Icon(Icons.add),
              label: const Text('Opsi'),
            ),
          ),
        ],
      ),
    ),
  );
}
