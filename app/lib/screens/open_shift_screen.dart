import 'package:flutter/material.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'login_screen.dart';

/// Open a shift with the starting cash in the drawer.
class OpenShiftScreen extends StatefulWidget {
  const OpenShiftScreen({super.key, required this.session});
  final Session session;
  @override
  State<OpenShiftScreen> createState() => _OpenShiftScreenState();
}

class _OpenShiftScreenState extends State<OpenShiftScreen> {
  int cash = 0;
  bool busy = false;

  Future<void> open() async {
    setState(() => busy = true);
    try {
      await widget.session.openShift(cash);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Buka shift'),
            Text('${s.staffName ?? ''} · ${s.outletLabel}', style: context.caption),
          ],
        ),
        actions: [
          if (s.canSetUp)
            IconButton(
              tooltip: 'Outlet & kasir',
              icon: const Icon(Icons.storefront_outlined),
              onPressed: busy
                  ? null
                  : () => Navigator.of(
                      context,
                    ).push(MaterialPageRoute(builder: (_) => LoginScreen(session: s, ownerTools: true))),
            ),
          TextButton(onPressed: s.switchPerson, child: const Text('Ganti kasir')),
        ],
      ),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            children: [
              Panel(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text('Modal awal di laci', style: context.caption),
                    const SizedBox(height: 6),
                    Amount(cash, style: T.amountXL),
                  ],
                ),
              ),
              const Spacer(),
              Keypad(keyHeight: 64, onKey: (k) => setState(() => cash = applyKey(cash, k))),
              const SizedBox(height: 12),
              SizedBox(
                width: double.infinity,
                child: PrimaryButton(label: 'Buka shift', busy: busy, onPressed: open),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
