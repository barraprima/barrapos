import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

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
            Text(
              '${s.staffName ?? ''} · ${s.outletLabel}',
              style: const TextStyle(fontSize: 14, color: C.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => confirmSignOut(context, s.signOut, s.staffName), child: const Text('Keluar')),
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
                    const Text('Modal awal di laci', style: TextStyle(color: C.muted, fontSize: 15)),
                    const SizedBox(height: 6),
                    Text(rupiah(cash), style: const TextStyle(fontSize: 40, fontWeight: FontWeight.w800)),
                  ],
                ),
              ),
              const Spacer(),
              Keypad(onKey: (k) => setState(() => cash = applyKey(cash, k))),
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
