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
import 'home_tab.dart';
import 'shift_tab.dart';

/// Home · Pesanan · Kasir (floating, centre) · Shift · Lainnya, for every
/// role. Basic outlets show Transaksi in the Pesanan slot. A tablet gets a
/// side rail with the same sections.
class HomeShell extends StatefulWidget {
  const HomeShell({super.key, required this.session});
  final Session session;
  @override
  State<HomeShell> createState() => HomeShellState();

  static HomeShellState? of(BuildContext context) => context.findAncestorStateOfType<HomeShellState>();
}

class HomeShellState extends State<HomeShell> {
  String tab = 'home';
  late final StreamSubscription<PaymentEvent> sub;
  final feedKey = GlobalKey<FeedTabState>();
  final ordersKey = GlobalKey<OrdersTabState>();
  final homeKey = GlobalKey<HomeTabState>();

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
      case 'checkout':
        widget.session.refreshMe();
      case 'orders':
        ordersKey.currentState?.reload();
      case 'transactions':
        feedKey.currentState?.reload();
      case 'home':
        homeKey.currentState?.reload();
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
          ('home', 'Home', Icons.home_outlined, HomeTab(key: homeKey, session: s)),
          if (s.pro)
            ('orders', 'Pesanan', Icons.receipt_long_outlined, OrdersTab(key: ordersKey, session: s))
          else
            ('transactions', 'Transaksi', Icons.receipt_long_outlined, FeedTab(key: feedKey, session: s)),
          ('checkout', 'Kasir', Icons.point_of_sale, s.pro ? MenuTab(session: s) : CashierTab(session: s)),
          ('shift', 'Shift', Icons.payments_outlined, ShiftTab(session: s)),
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
                  color: context.palette.navyInk,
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
        final onCheckout = tabs[index].$1 == 'checkout';
        Widget navItem((String, String, IconData, Widget) t) {
          final on = t.$1 == tabs[index].$1;
          return Expanded(
            child: InkWell(
              onTap: () => go(t.$1),
              child: SizedBox(
                height: 64,
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Icon(t.$3, color: on ? context.accentDeep : context.palette.muted),
                    const SizedBox(height: 2),
                    Text(
                      t.$2,
                      style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: on ? context.accentDeep : context.palette.muted),
                    ),
                  ],
                ),
              ),
            ),
          );
        }

        final side = tabs.where((t) => t.$1 != 'checkout').toList();
        return Scaffold(
          // Room for the floating Kasir button above the bar.
          body: Padding(padding: const EdgeInsets.only(bottom: 26), child: stack),
          floatingActionButtonLocation: FloatingActionButtonLocation.centerDocked,
          floatingActionButton: SizedBox(
            width: 68,
            height: 68,
            child: FloatingActionButton(
              heroTag: 'checkout',
              elevation: onCheckout ? 2 : 6,
              backgroundColor: onCheckout && !context.palette.dark ? context.accentDeep : context.accent,
              foregroundColor: Colors.white,
              shape: const CircleBorder(),
              tooltip: 'Kasir',
              onPressed: () => go('checkout'),
              child: const Icon(Icons.point_of_sale, size: 30),
            ),
          ),
          bottomNavigationBar: BottomAppBar(
            color: context.palette.surface,
            elevation: 8,
            shadowColor: const Color(0x2217181C),
            padding: EdgeInsets.zero,
            height: 68,
            shape: const CircularNotchedRectangle(),
            notchMargin: 6,
            child: Row(
              children: [
                navItem(side[0]),
                navItem(side[1]),
                SizedBox(
                  width: 84,
                  child: Padding(
                    padding: const EdgeInsets.only(top: 40),
                    child: Text(
                      'Kasir',
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w600,
                        color: onCheckout ? context.accentDeep : context.palette.muted,
                      ),
                    ),
                  ),
                ),
                navItem(side[2]),
                navItem(side[3]),
              ],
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
        border: Border(left: BorderSide(color: selected ? context.accent : Colors.transparent, width: 3)),
      ),
      child: Column(
        children: [
          Icon(icon, color: selected ? Colors.white : context.palette.faint),
          const SizedBox(height: 4),
          Text(
            label,
            style: TextStyle(fontSize: 11, fontWeight: FontWeight.w600, color: selected ? Colors.white : context.palette.faint),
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
      if (title != null) Text(s.outletLabel, overflow: TextOverflow.ellipsis, style: context.caption),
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
      Text('Shift tetap terbuka saat ganti kasir. HP tetap mengumumkan pembayaran.', style: context.caption),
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
        ? (session.connection == 'connecting' ? 'Menyambung' : 'Terputus', context.palette.wait, context.palette.waitSoft)
        : session.speak
        ? ('Suara aktif', context.palette.paid, context.palette.paidSoft)
        : ('Suara mati', context.palette.muted, context.palette.field);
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
