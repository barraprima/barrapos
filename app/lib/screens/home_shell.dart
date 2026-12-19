import 'dart:async';

import 'package:flutter/material.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import 'cashier_tab.dart';
import 'feed_tab.dart';
import 'paid_screen.dart';
import 'pro/menu_tab.dart';
import 'pro/orders_tab.dart';
import 'settings_tab.dart';
import 'shift_tab.dart';

/// Tabs: Kasir, Transaksi, Shift, Pengaturan. Any payment announced while
/// the app is open shows the "Pembayaran diterima" screen.
class HomeShell extends StatefulWidget {
  const HomeShell({super.key, required this.session});
  final Session session;
  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  int tab = 0;
  late final StreamSubscription<PaymentEvent> sub;
  final feedKey = GlobalKey<FeedTabState>();
  final ordersKey = GlobalKey<OrdersTabState>();

  @override
  void initState() {
    super.initState();
    sub = widget.session.payments.listen((p) {
      feedKey.currentState?.reload();
      if (!mounted || (p.intentId.isNotEmpty && p.intentId == widget.session.showingIntent)) return;
      Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => PaidScreen(session: widget.session, payment: p),
        ),
      );
    });
  }

  @override
  void dispose() {
    sub.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final pro = s.pro;
    final pages = [
      if (pro) MenuTab(session: s) else CashierTab(session: s),
      if (pro) OrdersTab(key: ordersKey, session: s),
      FeedTab(key: feedKey, session: s),
      ShiftTab(session: s),
      SettingsTab(session: s),
    ];
    if (tab >= pages.length) tab = 0;
    return Scaffold(
      body: IndexedStack(index: tab, children: pages),
      bottomNavigationBar: Container(
        decoration: const BoxDecoration(
          border: Border(top: BorderSide(color: C.line)),
        ),
        child: NavigationBar(
          selectedIndex: tab,
          onDestinationSelected: (i) {
            setState(() => tab = i);
            final name = pro
                ? ['kasir', 'pesanan', 'transaksi', 'shift', 'set'][i]
                : ['kasir', 'transaksi', 'shift', 'set'][i];
            if (name == 'pesanan') ordersKey.currentState?.reload();
            if (name == 'transaksi') feedKey.currentState?.reload();
            if (name == 'shift') widget.session.refreshShift();
          },
          destinations: [
            const NavigationDestination(icon: Icon(Icons.calculate_outlined), label: 'Kasir'),
            if (pro) const NavigationDestination(icon: Icon(Icons.receipt_long_outlined), label: 'Pesanan'),
            const NavigationDestination(icon: Icon(Icons.format_list_bulleted), label: 'Transaksi'),
            const NavigationDestination(icon: Icon(Icons.schedule), label: 'Shift'),
            const NavigationDestination(icon: Icon(Icons.settings_outlined), label: 'Pengaturan'),
          ],
        ),
      ),
    );
  }
}

/// "Suara aktif" chip: green when connected and speaking, amber otherwise.
class SoundChip extends StatelessWidget {
  const SoundChip({super.key, required this.session});
  final Session session;
  @override
  Widget build(BuildContext context) {
    final ok = session.connection == 'connected';
    final (label, fg, bg) = !ok
        ? (session.connection == 'connecting' ? 'Menyambung…' : 'Terputus', C.warn, C.warnSoft)
        : session.speak
        ? ('Suara aktif', C.green, const Color(0xFFF0FDF4))
        : ('Suara mati', C.muted, C.field);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: fg.withValues(alpha: .3)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(ok && session.speak ? Icons.volume_up_outlined : Icons.volume_off_outlined, size: 18, color: fg),
          const SizedBox(width: 6),
          Text(
            label,
            style: TextStyle(color: fg, fontWeight: FontWeight.w700),
          ),
        ],
      ),
    );
  }
}
