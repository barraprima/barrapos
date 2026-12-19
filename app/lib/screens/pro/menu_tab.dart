import 'package:flutter/material.dart';

import '../../core/cart.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../home_shell.dart';
import 'checkout_screen.dart';
import 'option_sheet.dart';

/// Pro Kasir: menu grid by category, cart bar at the bottom.
class MenuTab extends StatefulWidget {
  const MenuTab({super.key, required this.session});
  final Session session;
  @override
  State<MenuTab> createState() => _MenuTabState();
}

class _MenuTabState extends State<MenuTab> {
  String category = '';
  String query = '';
  bool loading = true;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    await widget.session.loadMenu();
    if (mounted) setState(() => loading = false);
  }

  Future<void> tap(Map<String, dynamic> item) async {
    if (item['available'] == false) return showError(context, '${item['name']} sedang habis');
    final groups = (item['option_groups'] as List? ?? []);
    if (groups.isEmpty) {
      widget.session.cart.add(CartLine(item: item, options: []));
      return;
    }
    final line = await showOptionSheet(context, item);
    if (line != null) widget.session.cart.add(line);
  }

  Future<void> toggleSoldOut(Map<String, dynamic> item) async {
    final available = item['available'] != false;
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(available ? 'Tandai ${item['name']} habis?' : '${item['name']} tersedia lagi?'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: Text(available ? 'Habis' : 'Tersedia')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.session.call(
        () => widget.session.api.put('/menu/items/${item['id']}/available', {'available': !available}),
      );
      await reload();
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: Listenable.merge([s, s.cart]),
      builder: (context, _) {
        final menu = s.menu;
        final q = query.toLowerCase();
        final items = (menu?.items ?? [])
            .where((i) => category.isEmpty || i['category_id'] == category)
            .where((i) => q.isEmpty || '${i['name']}'.toLowerCase().contains(q))
            .toList();
        return Scaffold(
          appBar: AppBar(
            toolbarHeight: 72,
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(s.outletLabel, overflow: TextOverflow.ellipsis),
                Text(
                  s.staffName ?? '',
                  style: const TextStyle(fontSize: 15, color: C.muted, fontWeight: FontWeight.w400),
                ),
              ],
            ),
            actions: [
              Padding(
                padding: const EdgeInsets.only(right: 16),
                child: SoundChip(session: s),
              ),
            ],
          ),
          body: loading && menu == null
              ? const Center(child: CircularProgressIndicator())
              : menu == null || menu.items.isEmpty
              ? const Padding(
                  padding: EdgeInsets.all(24),
                  child: Text(
                    'Menu masih kosong. Pemilik bisa mengisinya di portal (Kelola → Menu).',
                    style: TextStyle(color: C.muted, fontSize: 16),
                  ),
                )
              : RefreshIndicator(
                  onRefresh: reload,
                  child: CustomScrollView(
                    slivers: [
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
                        sliver: SliverToBoxAdapter(
                          child: TextField(
                            decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Cari menu'),
                            onChanged: (v) => setState(() => query = v),
                          ),
                        ),
                      ),
                      SliverToBoxAdapter(
                        child: SizedBox(
                          height: 56,
                          child: ListView(
                            scrollDirection: Axis.horizontal,
                            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
                            children: [
                              for (final (id, name) in [
                                ('', 'Semua'),
                                for (final c in menu.categories) ('${c['id']}', '${c['name']}'),
                              ])
                                Padding(
                                  padding: const EdgeInsets.only(right: 8),
                                  child: ChoiceChip(
                                    label: Text(name),
                                    selected: category == id,
                                    showCheckmark: false,
                                    selectedColor: C.ink,
                                    labelStyle: TextStyle(
                                      color: category == id ? Colors.white : C.muted,
                                      fontWeight: FontWeight.w600,
                                    ),
                                    backgroundColor: Colors.white,
                                    side: const BorderSide(color: C.line),
                                    shape: const StadiumBorder(),
                                    onSelected: (_) => setState(() => category = id),
                                  ),
                                ),
                            ],
                          ),
                        ),
                      ),
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                        sliver: SliverGrid.count(
                          crossAxisCount: 2,
                          mainAxisSpacing: 10,
                          crossAxisSpacing: 10,
                          childAspectRatio: 1.75,
                          children: [
                            for (final i in items)
                              _ItemTile(i, s.cart.qtyOf('${i['id']}'), () => tap(i), () => toggleSoldOut(i)),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
          bottomNavigationBar: s.cart.count == 0
              ? null
              : Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
                  child: Material(
                    color: C.blue,
                    borderRadius: BorderRadius.circular(14),
                    child: InkWell(
                      borderRadius: BorderRadius.circular(14),
                      onTap: () =>
                          Navigator.of(context).push(MaterialPageRoute(builder: (_) => CheckoutScreen(session: s))),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
                        child: Row(
                          children: [
                            Expanded(
                              child: Column(
                                mainAxisSize: MainAxisSize.min,
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text('${s.cart.count} item', style: const TextStyle(color: Colors.white70)),
                                  Text(
                                    rupiah(s.cart.subtotal),
                                    style: const TextStyle(
                                      color: Colors.white,
                                      fontSize: 20,
                                      fontWeight: FontWeight.w800,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            const Text(
                              'Lanjut',
                              style: TextStyle(color: Colors.white, fontSize: 18, fontWeight: FontWeight.w700),
                            ),
                            const Icon(Icons.chevron_right, color: Colors.white),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
        );
      },
    );
  }
}

class _ItemTile extends StatelessWidget {
  const _ItemTile(this.item, this.qty, this.onTap, this.onLongPress);
  final Map<String, dynamic> item;
  final int qty;
  final VoidCallback onTap, onLongPress;

  @override
  Widget build(BuildContext context) {
    final soldOut = item['available'] == false;
    return Material(
      color: soldOut ? C.field : Colors.white,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: qty > 0 ? C.blue : C.line, width: qty > 0 ? 2 : 1),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: onTap,
        onLongPress: onLongPress,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    child: Text(
                      '${item['name']}',
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(fontSize: 16, fontWeight: FontWeight.w600, color: soldOut ? C.muted : C.ink),
                    ),
                  ),
                  if (qty > 0)
                    CircleAvatar(
                      radius: 12,
                      backgroundColor: C.blue,
                      child: Text('$qty', style: const TextStyle(color: Colors.white, fontSize: 13)),
                    ),
                  if (soldOut)
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                      decoration: BoxDecoration(color: C.line, borderRadius: BorderRadius.circular(10)),
                      child: const Text(
                        'Habis',
                        style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: C.muted),
                      ),
                    ),
                ],
              ),
              const Spacer(),
              Text(rupiah(item['price'] as num), style: TextStyle(color: soldOut ? C.faint : C.muted, fontSize: 15)),
            ],
          ),
        ),
      ),
    );
  }
}
