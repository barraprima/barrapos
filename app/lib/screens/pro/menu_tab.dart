import 'package:flutter/material.dart';

import '../../core/cart.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import '../cashier_tab.dart';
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
    final stock = (item['has_choice_inventory'] == true ? (item['stock']?['quantity']) : item['sellable']) as int?;
    if (stock != null && widget.session.cart.qtyOf(item['id']) >= stock) {
      return showError(context, 'Stok tersisa $stock unit.');
    }
    final groups = (item['option_groups'] as List? ?? []);
    if (groups.isEmpty) {
      widget.session.cart.add(CartLine(item: item, options: []));
      return;
    }
    final line = await showOptionSheet(
      context,
      item,
      cart: widget.session.cart,
      limit: stock == null ? null : stock - widget.session.cart.qtyOf(item['id']),
    );
    if (line != null) widget.session.cart.add(line);
  }

  Future<void> toggleSoldOut(Map<String, dynamic> item) async {
    if (item['sellable'] == 0) return showError(context, 'Tambahkan stok di Inventori.');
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
        final amountMode = s.checkoutMode == 'amount';
        final append = s.cart.appendTo;
        final wide = MediaQuery.of(context).size.width >= 900;
        final page = Scaffold(
          appBar: homeBar(context, s),
          body: Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
                child: Segmented(
                  options: const [('menu', 'Menu'), ('amount', 'Nominal')],
                  value: amountMode ? 'amount' : 'menu',
                  onChanged: s.setCheckoutMode,
                ),
              ),
              if (append != null)
                Container(
                  margin: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                  padding: const EdgeInsets.fromLTRB(14, 4, 4, 4),
                  decoration: BoxDecoration(color: context.palette.waitSoft, borderRadius: BorderRadius.circular(12)),
                  child: Row(
                    children: [
                      Icon(Icons.add_circle_outline, color: context.palette.wait, size: 20),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          'Menambah pesanan ${append.label}',
                          style: T.strong.copyWith(color: context.palette.wait),
                        ),
                      ),
                      TextButton(onPressed: s.cart.clear, child: const Text('Batal')),
                    ],
                  ),
                ),
              Expanded(
                child: amountMode
                    ? CashierTab(session: s, embedded: true, onAddedToCart: () => s.setCheckoutMode('menu'))
                    : _menuBody(context, s, menu, items),
              ),
            ],
          ),
          bottomNavigationBar: amountMode || wide ? null : _cartBar(context, s),
        );
        if (!wide) return page;
        // Tablet: menu left, the bill panel always visible on the right.
        return Row(
          children: [
            Expanded(flex: 62, child: page),
            Container(width: 1, color: context.palette.line),
            Expanded(flex: 38, child: CheckoutScreen(session: s, embedded: true)),
          ],
        );
      },
    );
  }

  Widget _menuBody(BuildContext context, Session s, MenuData? menu, List<Map<String, dynamic>> items) =>
      loading && menu == null
      ? const Center(child: CircularProgressIndicator())
      : menu == null || menu.items.isEmpty
      ? Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'Menu masih kosong. Pemilik atau manajer bisa menambah produk di Lainnya → Produk.',
            style: TextStyle(color: context.palette.muted, fontSize: 16),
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
                            selectedColor: context.palette.navyInk,
                            labelStyle: TextStyle(
                              color: category == id ? Colors.white : context.palette.muted,
                              fontWeight: FontWeight.w600,
                            ),
                            backgroundColor: context.palette.surface,
                            side: BorderSide(color: context.palette.line),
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
                  crossAxisCount: MediaQuery.of(context).size.width >= 900
                      ? 4
                      : MediaQuery.of(context).size.width >= 600
                      ? 3
                      : 2,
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
        );

  Widget? _cartBar(BuildContext context, Session s) {
    if (s.cart.count == 0) return null;
    final append = s.cart.appendTo;
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
        child: Material(
          color: context.palette.navyInk,
          borderRadius: BorderRadius.circular(14),
          elevation: 6,
          shadowColor: const Color(0x1A17181C),
          child: InkWell(
            borderRadius: BorderRadius.circular(14),
            onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => CheckoutScreen(session: s))),
            child: SizedBox(
              height: 64,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 18),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(
                        '${s.cart.count} item · ${rupiah(s.cart.subtotal)}',
                        style: const TextStyle(
                          color: Colors.white,
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                          fontFeatures: tnum,
                        ),
                      ),
                    ),
                    Text(
                      append == null ? 'Lanjut' : 'Kirim',
                      style: TextStyle(color: context.accent, fontSize: 16, fontWeight: FontWeight.w700),
                    ),
                    Icon(Icons.arrow_forward, color: context.accent, size: 20),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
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
      color: soldOut ? context.palette.field : context.palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: qty > 0 ? context.accent : context.palette.line, width: qty > 0 ? 2 : 1),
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
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                        color: soldOut ? context.palette.muted : context.palette.ink,
                      ),
                    ),
                  ),
                  if (qty > 0)
                    CircleAvatar(
                      radius: 12,
                      backgroundColor: context.accent,
                      child: Text('$qty', style: const TextStyle(color: Colors.white, fontSize: 13)),
                    ),
                  if (soldOut)
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                      decoration: BoxDecoration(color: context.palette.line, borderRadius: BorderRadius.circular(10)),
                      child: Text(
                        'Habis',
                        style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: context.palette.muted),
                      ),
                    ),
                ],
              ),
              const Spacer(),
              FittedBox(
                fit: BoxFit.scaleDown,
                child: Text(
                  [rupiah(item['price'] as num), if (item['sellable'] != null) 'Stok ${item['sellable']}'].join(' · '),
                  style: TextStyle(color: soldOut ? context.palette.faint : context.palette.muted, fontSize: 15),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
