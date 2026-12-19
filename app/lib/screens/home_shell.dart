import 'dart:async';

import 'package:flutter/material.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'cashier_tab.dart';
import 'feed_tab.dart';
import 'more_tab.dart';
import 'paid_screen.dart';
import 'pro/menu_tab.dart';
import 'pro/orders_tab.dart';
import 'shift_tab.dart';
import 'summary_tab.dart';

/// Pro: Kasir · Pesanan · Shift · Ringkasan* · Lainnya.
/// Basic: Kasir · Transaksi · Shift · Ringkasan* · Lainnya.
/// Ringkasan only for owners and managers. A tablet gets a side rail.
class HomeShell extends StatefulWidget {
  const HomeShell({super.key, required this.session});
  final Session session;
  @override
  State<HomeShell> createState() => HomeShellState();

  static HomeShellState? of(BuildContext context) => context.findAncestorStateOfType<HomeShellState>();
}

class HomeShellState extends State<HomeShell> {
  String tab = 'checkout';
  late final StreamSubscription<PaymentEvent> sub;
  final feedKey = GlobalKey<FeedTabState>();
  final ordersKey = GlobalKey<OrdersTabState>();
  final summaryKey = GlobalKey<SummaryTabState>();

  @override
  void initState() {
    super.initState();
    sub = widget.session.payments.listen((p) {
      feedKey.currentState?.reload();
      ordersKey.currentState?.reload();
      if (!mounted || (p.intentId.isNotEmpty && p.intentId == widget.session.showingIntent)) return;
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => PaidScreen(session: widget.session, payment: p)));
    });
  }

  @override
  void dispose() {
    sub.cancel();
    super.dispose();
  }

  /// Switches tab from inside a tab (e.g. a table's "Tambah" opens Kasir).
  void go(String name) {
    setState(() => tab = name);
    switch (name) {
      case 'orders':
        ordersKey.currentState?.reload();
      case 'transactions':
        feedKey.currentState?.reload();
      case 'summary':
        summaryKey.currentState?.reload();
      case 'shift':
        widget.session.refreshShift();
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) {
        final tabs = <(String, String, IconData, Widget)>[
          ('checkout', 'Kasir', Icons.point_of_sale_outlined, s.pro ? MenuTab(session: s) : CashierTab(session: s)),
          if (s.pro)
            ('orders', 'Pesanan', Icons.table_restaurant_outlined, OrdersTab(key: ordersKey, session: s))
          else
            ('transactions', 'Transaksi', Icons.receipt_long_outlined, FeedTab(key: feedKey, session: s)),
          ('shift', 'Shift', Icons.payments_outlined, ShiftTab(session: s)),
          if (s.manages) ('summary', 'Ringkasan', Icons.insights_outlined, SummaryTab(key: summaryKey, session: s)),
          ('more', 'Lainnya', Icons.more_horiz, MoreTab(session: s)),
        ];
        var index = tabs.indexWhere((t) => t.$1 == tab);
        if (index < 0) index = 0;
        final stack = IndexedStack(index: index, children: [for (final t in tabs) t.$4]);
        final wide = MediaQuery.of(context).size.width >= 900;
        if (wide) {
          return Scaffold(
            body: Row(
              children: [
                Container(
                  width: 88,
                  color: C.ink,
                  child: SafeArea(
                    child: Column(
                      children: [
                        const SizedBox(height: 16),
                        Container(
                          width: 48,
                          height: 48,
                          padding: const EdgeInsets.all(6),
                          decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12)),
                          child: Image.asset('assets/brand/mark.png'),
                        ),
                        const SizedBox(height: 24),
                        for (final (i, t) in tabs.indexed)
                          _RailItem(label: t.$2, icon: t.$3, selected: i == index, onTap: () => go(t.$1)),
                        const Spacer(),
                        GestureDetector(
                          onTap: () => showPersonSheet(context, s),
                          child: Avatar(s.staffName ?? '', size: 44),
                        ),
                        const SizedBox(height: 16),
                      ],
                    ),
                  ),
                ),
                Expanded(child: stack),
              ],
            ),
          );
        }
        return Scaffold(
          body: stack,
          bottomNavigationBar: Container(
            decoration: const BoxDecoration(border: Border(top: BorderSide(color: C.line))),
            child: NavigationBar(
              selectedIndex: index,
              labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
              onDestinationSelected: (i) => go(tabs[i].$1),
              destinations: [for (final t in tabs) NavigationDestination(icon: Icon(t.$3), label: t.$2)],
            ),
          ),
        );
      },
    );
  }
}

class _RailItem extends StatelessWidget {
  const _RailItem({required this.label, required this.icon, required this.selected, required this.onTap});
  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    child: Container(
      width: 88,
      padding: const EdgeInsets.symmetric(vertical: 12),
      decoration: BoxDecoration(
        border: Border(left: BorderSide(color: selected ? C.accent : Colors.transparent, width: 3)),
      ),
      child: Column(
        children: [
          Icon(icon, color: selected ? Colors.white : C.ink3),
          const SizedBox(height: 4),
          Text(
            label,
            style: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: selected ? Colors.white : C.ink3),
          ),
        ],
      ),
    ),
  );
}

/// The header of every tab: title (outlet), the sound status and the
/// person on duty (tap: Ganti kasir).
PreferredSizeWidget homeBar(BuildContext context, Session s, {String? title, List<Widget> actions = const []}) => AppBar(
  toolbarHeight: 64,
  titleSpacing: 16,
  title: Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text(title ?? s.outletLabel, overflow: TextOverflow.ellipsis, style: T.heading),
      if (title != null) Text(s.outletLabel, overflow: TextOverflow.ellipsis, style: T.caption),
    ],
  ),
  actions: [
    ...actions,
    SoundChip(session: s, compact: true),
    const SizedBox(width: 8),
    if (MediaQuery.of(context).size.width < 900)
      Padding(
        padding: const EdgeInsets.only(right: 12),
        child: GestureDetector(
          onTap: () => showPersonSheet(context, s),
          child: Avatar(s.staffName ?? '', size: 36),
        ),
      ),
  ],
);

/// Person on duty: Ganti kasir (PIN), or sign out.
Future<void> showPersonSheet(BuildContext context, Session s) => showSheet<void>(
  context,
  title: s.staffName ?? 'Kasir',
  builder: (c) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text('Shift tetap terbuka saat ganti kasir. HP tetap mengumumkan pembayaran.', style: T.caption),
      const SizedBox(height: 16),
      PrimaryButton(
        label: 'Ganti kasir',
        icon: Icons.switch_account_outlined,
        onPressed: () {
          Navigator.pop(c);
          s.switchPerson();
        },
      ),
    ],
  ),
);

/// "Suara aktif" chip: green when connected and speaking, amber otherwise.
class SoundChip extends StatelessWidget {
  const SoundChip({super.key, required this.session, this.compact = false});
  final Session session;
  final bool compact;
  @override
  Widget build(BuildContext context) {
    final ok = session.connection == 'connected';
    final (label, fg, bg) = !ok
        ? (session.connection == 'connecting' ? 'Menyambung' : 'Terputus', C.wait, C.waitSoft)
        : session.speak
        ? ('Suara aktif', C.paid, C.paidSoft)
        : ('Suara mati', C.ink2, C.surface2);
    return Container(
      padding: EdgeInsets.symmetric(horizontal: compact ? 10 : 14, vertical: 6),
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(999)),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(ok && session.speak ? Icons.volume_up_outlined : Icons.volume_off_outlined, size: 16, color: fg),
          const SizedBox(width: 6),
          Text(label, style: TextStyle(color: fg, fontSize: 12, fontWeight: FontWeight.w600)),
        ],
      ),
    );
  }
}
