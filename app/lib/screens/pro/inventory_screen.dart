import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/api.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

const _labels = {
  'opening': 'Stok awal',
  'in': 'Stok masuk',
  'out': 'Stok keluar',
  'count': 'Opname',
  'order': 'Pesanan',
  'cancel': 'Pembatalan',
};
typedef _Item = Map<String, dynamic>;

String _status(_Item item) {
  final stock = item['stock'];
  if (item['sellable'] == 0) return 'Habis';
  if (stock == null) return item['sellable'] == null ? 'Belum diatur' : 'Aman';
  if (stock['quantity'] == 0) return 'Habis';
  return stock['quantity'] <= stock['minimum'] ? 'Menipis' : 'Aman';
}

class InventoryScreen extends StatefulWidget {
  const InventoryScreen({super.key, required this.session});
  final Session session;
  @override
  State<InventoryScreen> createState() => _InventoryState();
}

class _InventoryState extends State<InventoryScreen> {
  List<_Item>? products;
  List<_Item> ingredients = [];
  _Item recipes = {};
  String tab = 'Produk';
  List<_Item>? get items => tab == 'Bahan' ? ingredients : products;
  String query = '', filter = 'Semua';
  bool failed = false;
  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    final s = widget.session;
    try {
      final menu = await s.call(() => s.api.get('/manage/inventory/${s.me['outlet_id']}'));
      if (mounted) {
        setState(() {
          ingredients = (menu['ingredients'] as List).cast<_Item>();
          recipes = menu['recipes'];
          products = [
            for (final item in menu['items'] as List) ...[
              item,
              for (final g in item['option_groups'] as List? ?? [])
                for (final o in g['options'] as List)
                  <String, dynamic>{
                    ...o,
                    'name': "${item['name']} · ${g['name']} · ${o['name']}",
                    'choice': true,
                    'defaultMode': g['min_select'] == 1 && g['max_select'] == 1 ? 'replace' : 'add',
                  },
            ],
          ];
          failed = false;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() => failed = true);
        showError(context, e);
      }
    }
  }

  String recipeSummary(_Item item) {
    final recipe = recipes[item['id']];
    final count = recipe?['parts']?.length ?? 0;
    return [
      if (item['choice'] == true) count == 0 ? 'Ikuti produk' : _modes[recipe?['mode']],
      '$count bahan',
      if (item['sellable'] != null) '${item['sellable']} porsi tersedia',
    ].join(' · ');
  }

  Future<void> edit([_Item? item]) async {
    final changed = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) => item == null || tab == 'Resep'
            ? _Setup(widget.session, item, ingredients, recipes[item?['id']])
            : _StockEditor(widget.session, item),
      ),
    );
    if (changed == true && mounted) {
      widget.session.loadMenu();
      await reload();
    }
  }

  @override
  Widget build(BuildContext context) {
    final visible = items
        ?.where(
          (i) =>
              (filter == 'Semua' || _status(i) == filter) &&
              "${i['name']} ${i['stock']?['sku'] ?? ''}".toLowerCase().contains(query),
        )
        .toList();
    return Scaffold(
      appBar: AppBar(
        title: const Text('Inventori'),
        actions: [
          if (tab == 'Bahan') IconButton(tooltip: 'Tambah bahan', icon: const Icon(Icons.add), onPressed: () => edit()),
        ],
      ),
      body: SafeArea(
        child: failed
            ? Center(
                child: TextButton(onPressed: reload, child: const Text('Muat ulang')),
              )
            : visible == null
            ? const Center(child: CircularProgressIndicator())
            : RefreshIndicator(
                onRefresh: reload,
                child: ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.all(16),
                  children: [
                    Text(widget.session.outletLabel, style: T.strong),
                    const SizedBox(height: 16),
                    SegmentedButton<String>(
                      showSelectedIcon: false,
                      segments: [
                        for (final t in ['Produk', 'Bahan', 'Resep']) ButtonSegment(value: t, label: Text(t)),
                      ],
                      selected: {tab},
                      onSelectionChanged: (v) => setState(() {
                        tab = v.first;
                        query = '';
                        filter = 'Semua';
                      }),
                    ),
                    const SizedBox(height: 12),
                    if (tab == 'Resep')
                      const Padding(
                        padding: EdgeInsets.only(bottom: 12),
                        child: Text(
                          'Pilih produk untuk mengatur bahan per porsi. Jika stok produk juga diatur, keduanya akan berkurang.',
                        ),
                      ),
                    TextField(
                      key: ValueKey(tab),
                      decoration: InputDecoration(
                        prefixIcon: const Icon(Icons.search),
                        hintText: tab == 'Bahan' ? 'Cari bahan' : 'Cari produk',
                      ),
                      onChanged: (v) => setState(() => query = v.trim().toLowerCase()),
                    ),
                    const SizedBox(height: 10),
                    if (tab != 'Resep')
                      SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: Row(
                          children: [
                            for (final f in ['Semua', 'Menipis', 'Habis', 'Belum diatur', 'Aman'])
                              Padding(
                                padding: const EdgeInsets.only(right: 8),
                                child: ChoiceChip(
                                  showCheckmark: false,
                                  label: Text('$f · ${items!.where((i) => f == 'Semua' || _status(i) == f).length}'),
                                  selected: f == filter,
                                  onSelected: (_) => setState(() => filter = f),
                                ),
                              ),
                          ],
                        ),
                      ),
                    const SizedBox(height: 12),
                    if (visible.isEmpty)
                      Text(
                        items!.isEmpty
                            ? (tab == 'Bahan' ? 'Tekan + untuk menambah bahan.' : 'Tambahkan produk di menu Produk.')
                            : 'Tidak ada produk yang sesuai.',
                      ),
                    for (final item in visible)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Panel(
                          padding: EdgeInsets.zero,
                          child: ListTile(
                            title: Text(item['name'], style: T.strong),
                            leading: item['choice'] == true ? const Icon(Icons.subdirectory_arrow_right) : null,
                            subtitle: tab == 'Resep'
                                ? Text(recipeSummary(item))
                                : Text(
                                    [
                                      _status(item),
                                      if (item['stock']?['sku'] != null) item['stock']['sku'],
                                      if (item['stock'] != null) 'Min. ${item['stock']['minimum']}',
                                      if (recipes[item['id']]?['parts']?.isNotEmpty == true)
                                        'Resep · ${item['sellable']} porsi',
                                      if (item['available'] == false) 'Dijeda manual',
                                    ].join(' · '),
                                  ),
                            trailing: tab == 'Resep'
                                ? const Icon(Icons.chevron_right)
                                : Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      Text(
                                        '${item['stock']?['quantity'] ?? 'Atur'} ${item['unit'] ?? ''}',
                                        style: T.strong.copyWith(color: context.accentDeep),
                                      ),
                                      const Icon(Icons.chevron_right),
                                    ],
                                  ),
                            onTap: () => edit(item),
                          ),
                        ),
                      ),
                  ],
                ),
              ),
      ),
    );
  }
}

class _StockEditor extends StatefulWidget {
  const _StockEditor(this.session, this.item);
  final Session session;
  final _Item item;
  @override
  State<_StockEditor> createState() => _StockEditorState();
}

class _StockEditorState extends State<_StockEditor> {
  _Item? get stock => widget.item['stock'];
  String get path => '/manage/inventory/${widget.session.me['outlet_id']}/${widget.item['id']}';
  late String kind = stock == null ? 'opening' : 'in';
  final quantity = TextEditingController(), note = TextEditingController();
  late String sku = stock?['sku'] ?? '';
  late final minimum = TextEditingController(text: '${stock?['minimum'] ?? 0}');
  bool busy = false;
  late final history = widget.session.call(() => widget.session.api.get(path));
  @override
  void dispose() {
    quantity.dispose();
    note.dispose();
    minimum.dispose();
    super.dispose();
  }

  Future<void> save() async {
    final q = int.tryParse(quantity.text), m = int.tryParse(minimum.text);
    if (q == null || m == null || q > 1000000000 || m > 1000000000 || (q == 0 && (kind == 'in' || kind == 'out'))) {
      return showError(context, 'Periksa jumlah dan batas minimum.');
    }
    if (kind == 'out' && q > stock!['quantity']) return showError(context, 'Stok tidak mencukupi.');
    if ((kind == 'out' || kind == 'count') && note.text.trim().isEmpty) {
      return showError(context, 'Isi alasan perubahan stok.');
    }
    if (utf8.encode(note.text).length > 500) return showError(context, 'Catatan terlalu panjang.');
    setState(() => busy = true);
    try {
      await widget.session.call(
        () => widget.session.api.post(path, {
          'kind': kind,
          if (widget.item['choice'] == true) 'sku': sku.trim(),
          'quantity': q,
          'minimum': m,
          'revision': stock?['revision'] ?? 0,
          'note': note.text.trim(),
        }),
      );
      if (mounted) {
        toast(context, 'Stok disimpan');
        Navigator.pop(context, true);
      }
    } catch (e) {
      if (!mounted) return;
      showError(context, e);
      if (e is ApiError && e.code == 'stock_changed') Navigator.pop(context, true);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Widget number(TextEditingController c, String label) => TextField(
    controller: c,
    keyboardType: TextInputType.number,
    inputFormatters: [FilteringTextInputFormatter.digitsOnly],
    decoration: InputDecoration(labelText: label),
  );
  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !busy,
    child: Scaffold(
      appBar: AppBar(title: Text(widget.item['name'])),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Text(
              [widget.session.outletLabel, if (widget.item['unit'] != null) widget.item['unit']].join(' · '),
              style: T.strong,
            ),
            const SizedBox(height: 12),
            if (stock != null) ...[
              Text('Stok saat ini · ${stock!['quantity']}', style: T.title),
              Wrap(
                spacing: 8,
                children: [
                  for (final k in ['in', 'out', 'count'])
                    ChoiceChip(
                      showCheckmark: false,
                      label: Text(_labels[k]!),
                      selected: k == kind,
                      onSelected: busy
                          ? null
                          : (_) => setState(() {
                              kind = k;
                              quantity.clear();
                            }),
                    ),
                ],
              ),
            ] else
              Text(
                widget.item['choice'] == true
                    ? 'Stok pilihan berkurang bersama stok produk jika keduanya diatur.'
                    : widget.item['sellable'] == null
                    ? 'Atur stok awal untuk mulai melacak produk ini di outlet ini.'
                    : 'Resep aktif. Jika stok awal diatur, pesanan akan mengurangi stok produk dan bahan.',
              ),
            const SizedBox(height: 16),
            number(quantity, kind == 'count' ? 'Jumlah fisik setelah dihitung' : _labels[kind]!),
            const SizedBox(height: 16),
            number(minimum, 'Batas stok menipis'),
            if (widget.item['choice'] == true) ...[
              const SizedBox(height: 16),
              TextFormField(
                initialValue: sku,
                maxLength: 64,
                decoration: const InputDecoration(labelText: 'SKU pilihan (opsional)'),
                onChanged: (v) => sku = v,
              ),
            ],
            const SizedBox(height: 16),
            TextField(
              controller: note,
              decoration: InputDecoration(
                labelText: kind == 'out' || kind == 'count' ? 'Alasan (wajib)' : 'Catatan (opsional)',
              ),
            ),
            const SizedBox(height: 16),
            PrimaryButton(label: 'Simpan stok', busy: busy, onPressed: save),
            if (stock != null) ...[
              const SizedBox(height: 24),
              const Text('Riwayat stok', style: T.heading),
              FutureBuilder<_Item>(
                future: history,
                builder: (context, snap) {
                  if (snap.hasError) return const Text('Gagal memuat riwayat.');
                  if (!snap.hasData) return const LinearProgressIndicator();
                  return Column(
                    children: [
                      for (final row in snap.data!['movements'] as List)
                        ListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text([_labels[row['kind']], if (row['note'] != '') row['note']].join(' · ')),
                          subtitle: Text(fullTime(DateTime.parse(row['created_at']))),
                          trailing: Text(
                            '${row['delta'] > 0 ? '+' : ''}${row['delta']} → ${row['balance']}',
                            style: T.strong,
                          ),
                        ),
                    ],
                  );
                },
              ),
            ],
          ],
        ),
      ),
    ),
  );
}

const _modes = {'replace': 'Ganti resep', 'add': 'Tambahan', 'swap': 'Substitusi'};

class _Setup extends StatefulWidget {
  const _Setup(this.session, this.product, this.ingredients, this.recipe);
  final Session session;
  final _Item? product, recipe;
  final List<_Item> ingredients;
  @override
  State<_Setup> createState() => _SetupState();
}

class _SetupState extends State<_Setup> {
  bool busy = false;
  bool get isRecipe => widget.product != null;
  String name = '', unit = 'g', query = '';
  int? initial, minimum = 0;
  bool get choice => widget.product?['choice'] == true;
  late String mode = widget.recipe?['mode'] ?? widget.product?['defaultMode'] ?? 'replace';
  late String? source = widget.recipe?['source'];
  late final parts = Map<String, int>.from(widget.recipe?['parts'] ?? {});
  Future<void> save() async {
    if (isRecipe) {
      if (mode == 'swap' && parts.isNotEmpty && (source == null || parts.length != 1 || parts.containsKey(source))) {
        return showError(context, 'Pilih bahan asal dan isi satu bahan pengganti yang berbeda.');
      }
      if (parts.values.any((v) => v <= 0 || v > 1000000000)) return showError(context, 'Periksa jumlah bahan.');
    } else if (name.trim().isEmpty ||
        initial == null ||
        minimum == null ||
        initial! > 1000000000 ||
        minimum! > 1000000000) {
      return showError(context, 'Periksa nama dan jumlah bahan.');
    }
    final s = widget.session;
    final base = '/manage/inventory/${s.me['outlet_id']}';
    setState(() => busy = true);
    try {
      await s.call(
        () => isRecipe
            ? s.api.post('$base/${widget.product!['id']}/recipe', {
                'parts': parts,
                if (choice) 'mode': mode,
                if (choice && mode == 'swap') 'source': source,
                'revision': widget.recipe?['revision'] ?? 0,
              })
            : s.api.post('$base/ingredients', {'name': name, 'quantity': initial, 'minimum': minimum, 'unit': unit}),
      );
      if (mounted) {
        toast(context, isRecipe ? 'Resep disimpan' : 'Bahan ditambahkan');
        Navigator.pop(context, true);
      }
    } catch (e) {
      if (!mounted) return;
      showError(context, e);
      if (e is ApiError && e.code == 'stock_changed') Navigator.pop(context, true);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Widget amount(String label, String value, ValueChanged<String> onChanged, {String? id}) => Padding(
    key: ValueKey(id ?? label),
    padding: const EdgeInsets.only(top: 16),
    child: TextFormField(
      initialValue: value,
      keyboardType: TextInputType.number,
      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
      decoration: InputDecoration(labelText: label),
      onChanged: onChanged,
    ),
  );
  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !busy,
    child: Scaffold(
      appBar: AppBar(title: Text(isRecipe ? 'Resep · ${widget.product!['name']}' : 'Tambah bahan')),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Text(widget.session.outletLabel, style: T.strong),
            const SizedBox(height: 16),
            if (isRecipe) ...[
              if (widget.ingredients.isEmpty)
                const Text('Tambahkan bahan di tab Bahan terlebih dahulu.')
              else ...[
                if (choice) ...[
                  Wrap(
                    spacing: 8,
                    children: [
                      for (final entry in _modes.entries)
                        ChoiceChip(
                          label: Text(entry.value),
                          selected: mode == entry.key,
                          onSelected: (_) => setState(() => mode = entry.key),
                        ),
                    ],
                  ),
                  Text(switch (mode) {
                    'add' => 'Tambahkan bahan di bawah ke resep per porsi.',
                    'swap' => 'Pilih bahan asal lalu isi jumlah satu bahan pengganti.',
                    _ => 'Ganti seluruh resep produk. Kosongkan semua bahan untuk mengikuti resep produk.',
                  }),
                  if (mode == 'swap') ...[
                    const SizedBox(height: 8),
                    const Text('Bahan asal', style: T.strong),
                    Wrap(
                      spacing: 8,
                      children: [
                        for (final i in widget.ingredients)
                          ChoiceChip(
                            label: Text(i['name']),
                            selected: source == i['id'],
                            onSelected: (_) => setState(() => source = i['id']),
                          ),
                      ],
                    ),
                    const Text('Bahan pengganti', style: T.strong),
                  ],
                ] else
                  const Text('Isi jumlah per porsi. Kosongkan untuk menghapus bahan dari resep.'),
                const SizedBox(height: 12),
                TextField(
                  decoration: const InputDecoration(hintText: 'Cari bahan', prefixIcon: Icon(Icons.search)),
                  onChanged: (v) => setState(() => query = v.toLowerCase().trim()),
                ),
                for (final i in widget.ingredients.where((i) => i['name'].toString().toLowerCase().contains(query)))
                  amount(
                    "${i['name']} (${i['unit']})",
                    '${parts[i['id']] ?? ''}',
                    (v) => setState(() {
                      if (v.isEmpty) {
                        parts.remove(i['id']);
                      } else {
                        parts[i['id']] = int.tryParse(v) ?? 0;
                      }
                    }),
                    id: i['id'],
                  ),
                const SizedBox(height: 16),
                Text(
                  parts.isEmpty
                      ? (choice ? 'Ikuti resep produk' : 'Tanpa bahan · pengurangan bahan dinonaktifkan')
                      : '${parts.length} bahan per porsi',
                  style: T.strong,
                ),
              ],
            ] else ...[
              TextField(
                decoration: const InputDecoration(labelText: 'Nama bahan'),
                onChanged: (v) => name = v,
              ),
              const SizedBox(height: 12),
              SegmentedButton<String>(
                segments: [
                  for (final u in ['g', 'ml', 'pcs']) ButtonSegment(value: u, label: Text(u)),
                ],
                selected: {unit},
                onSelectionChanged: (v) => setState(() => unit = v.first),
              ),
              amount('Stok awal', '', (v) => initial = int.tryParse(v)),
              amount('Batas stok menipis', '0', (v) => minimum = int.tryParse(v)),
            ],
            const SizedBox(height: 20),
            if (!isRecipe || widget.ingredients.isNotEmpty)
              PrimaryButton(label: isRecipe ? 'Simpan resep' : 'Simpan bahan', busy: busy, onPressed: save),
          ],
        ),
      ),
    ),
  );
}
