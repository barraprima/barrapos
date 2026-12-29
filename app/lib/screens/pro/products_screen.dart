import 'package:flutter/material.dart';

import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import 'item_edit_screen.dart';

/// Produk: owners and managers manage the menu from the app. Same rules as
/// the portal: owners and admins edit every item and category; an outlet
/// manager edits items of their outlet and the stock and price here.
class ProductsScreen extends StatefulWidget {
  const ProductsScreen({super.key, required this.session});
  final Session session;
  @override
  State<ProductsScreen> createState() => _ProductsScreenState();
}

class _ProductsScreenState extends State<ProductsScreen> {
  Map<String, dynamic>? menu;
  String query = '';

  Session get s => widget.session;
  String get outletId => '${s.me['outlet_id']}';
  bool get admin => s.role == 'owner' || s.role == 'admin';

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    try {
      final m = await s.call(() => s.api.get('/manage/menu?outlet_id=$outletId'));
      if (mounted) setState(() => menu = m);
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  /// Reloads this list and the cashier's menu.
  Future<void> changed() async {
    await load();
    await s.loadMenu();
  }

  Future<void> setAvailable(Map<String, dynamic> it, bool available) async {
    try {
      await s.call(
        () => s.api.put('/manage/items/${it['id']}/outlets/$outletId', {
          'price': it['outlet_price'],
          'hidden': it['hidden'] == true,
          'available': available,
        }),
      );
      await changed();
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Future<void> edit([Map<String, dynamic>? item]) async {
    final cats = (menu?['categories'] as List? ?? []).cast<Map<String, dynamic>>();
    final saved = await Navigator.of(context).push<bool>(
      MaterialPageRoute(builder: (_) => ItemEditScreen(session: s, item: item, categories: cats)),
    );
    if (saved == true) await changed();
  }

  Future<void> categories() async {
    await showSheet<void>(context, title: 'Kategori', builder: (c) => _Categories(session: s, menu: menu ?? {}));
    await changed();
  }

  @override
  Widget build(BuildContext context) {
    final m = menu;
    final cats = (m?['categories'] as List? ?? []).cast<Map<String, dynamic>>();
    final q = query.toLowerCase();
    final items = (m?['items'] as List? ?? [])
        .cast<Map<String, dynamic>>()
        .where((i) => q.isEmpty || '${i['name']}'.toLowerCase().contains(q))
        .toList();
    final groups = <(String, List<Map<String, dynamic>>)>[
      for (final c in cats) ('${c['name']}', items.where((i) => i['category_id'] == c['id']).toList()),
      ('Tanpa kategori', items.where((i) => cats.every((c) => c['id'] != i['category_id'])).toList()),
    ].where((g) => g.$2.isNotEmpty).toList();
    return Scaffold(
      appBar: AppBar(
        title: const Text('Produk'),
        actions: [if (admin) TextButton(onPressed: m == null ? null : categories, child: const Text('Kategori'))],
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: 'add-item',
        backgroundColor: context.accent,
        foregroundColor: Colors.white,
        onPressed: m == null ? null : () => edit(),
        icon: const Icon(Icons.add),
        label: const Text('Produk', style: TextStyle(fontWeight: FontWeight.w700)),
      ),
      body: m == null
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: load,
              child: ListView(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 96),
                children: [
                  TextField(
                    decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Cari produk'),
                    onChanged: (v) => setState(() => query = v),
                  ),
                  if (items.isEmpty)
                    Padding(
                      padding: EdgeInsets.symmetric(vertical: 32),
                      child: Text('Belum ada produk. Ketuk + Produk untuk menambah.', style: context.caption, textAlign: TextAlign.center),
                    ),
                  for (final (name, list) in groups) ...[
                    SectionLabel(name),
                    Panel(
                      padding: EdgeInsets.zero,
                      child: Column(
                        children: [
                          for (final (i, it) in list.indexed) ...[
                            if (i > 0) const Divider(),
                            _ItemRow(it, onTap: () => edit(it), onAvailable: (v) => setAvailable(it, v)),
                          ],
                        ],
                      ),
                    ),
                  ],
                ],
              ),
            ),
    );
  }
}

class _ItemRow extends StatelessWidget {
  const _ItemRow(this.it, {required this.onTap, required this.onAvailable});
  final Map<String, dynamic> it;
  final VoidCallback onTap;
  final ValueChanged<bool> onAvailable;
  @override
  Widget build(BuildContext context) {
    final available = it['available'] != false;
    final groups = (it['option_groups'] as List? ?? []).map((g) => '${g['name']}').join(', ');
    final outletPrice = it['outlet_price'];
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 10, 8, 10),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('${it['name']}', style: T.strong.copyWith(color: available ? context.palette.ink : context.palette.faint)),
                  Text(
                    [
                      outletPrice != null
                          ? '${rupiah(outletPrice as num)} di outlet ini'
                          : rupiah(it['base_price'] as num? ?? it['price'] as num),
                      if (groups.isNotEmpty) groups,
                      if (!available) 'habis',
                    ].join(' · '),
                    style: context.caption,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
              ),
            ),
            Switch(value: available, onChanged: onAvailable),
          ],
        ),
      ),
    );
  }
}

class _Categories extends StatefulWidget {
  const _Categories({required this.session, required this.menu});
  final Session session;
  final Map<String, dynamic> menu;
  @override
  State<_Categories> createState() => _CategoriesState();
}

class _CategoriesState extends State<_Categories> {
  late List<Map<String, dynamic>> cats = (widget.menu['categories'] as List? ?? []).cast<Map<String, dynamic>>().toList();
  final name = TextEditingController();

  Session get s => widget.session;

  Future<String?> ask(String title, String initial) {
    final c = TextEditingController(text: initial);
    return showDialog<String>(
      context: context,
      builder: (d) => AlertDialog(
        title: Text(title),
        content: TextField(controller: c, autofocus: true, textCapitalization: TextCapitalization.words),
        actions: [
          TextButton(onPressed: () => Navigator.pop(d), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(d, c.text.trim()), child: const Text('Simpan')),
        ],
      ),
    );
  }

  Future<void> add() async {
    final n = name.text.trim();
    if (n.isEmpty) return;
    try {
      final c = await s.call(() => s.api.post('/manage/categories', {'name': n, 'sort': cats.length + 1}));
      setState(() {
        cats.add(c);
        name.clear();
      });
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Future<void> rename(Map<String, dynamic> c) async {
    final n = await ask('Ubah nama kategori', '${c['name']}');
    if (n == null || n.isEmpty) return;
    try {
      await s.call(() => s.api.send('PATCH', '/manage/categories/${c['id']}', {'name': n}));
      setState(() => c['name'] = n);
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Future<void> remove(Map<String, dynamic> c) async {
    try {
      await s.call(() => s.api.send('DELETE', '/manage/categories/${c['id']}'));
      setState(() => cats.remove(c));
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text('Produk di kategori yang dihapus pindah ke "Tanpa kategori".', style: context.caption),
      const SizedBox(height: 8),
      ConstrainedBox(
        constraints: BoxConstraints(maxHeight: MediaQuery.of(context).size.height * .4),
        child: ListView(
          shrinkWrap: true,
          children: [
            for (final c in cats)
              ListTile(
                contentPadding: EdgeInsets.zero,
                title: Text('${c['name']}', style: T.strong),
                onTap: () => rename(c),
                trailing: IconButton(icon: Icon(Icons.delete_outline, color: context.palette.problem), onPressed: () => remove(c)),
              ),
          ],
        ),
      ),
      Row(
        children: [
          Expanded(
            child: TextField(
              controller: name,
              textCapitalization: TextCapitalization.words,
              decoration: const InputDecoration(hintText: 'Kategori baru, mis. Kopi'),
              onSubmitted: (_) => add(),
            ),
          ),
          const SizedBox(width: 8),
          FilledButton(onPressed: add, child: const Text('Tambah')),
        ],
      ),
    ],
  );
}
