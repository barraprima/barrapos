import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// J1 step 6, optional: add cashiers with a name and a PIN. An email is
/// only needed for a cashier who signs in on another phone; that is done
/// under Outlet & kasir.
class AddCashierScreen extends StatefulWidget {
  const AddCashierScreen({super.key, required this.session});
  final Session session;
  @override
  State<AddCashierScreen> createState() => _AddCashierScreenState();
}

class _AddCashierScreenState extends State<AddCashierScreen> {
  final name = TextEditingController();
  final pin = TextEditingController();
  final added = <String>[];
  bool busy = false;

  bool get valid => name.text.trim().isNotEmpty && RegExp(r'^\d{4,6}$').hasMatch(pin.text);

  Future<void> add() async {
    final setup = widget.session.ownerSetup;
    if (setup == null || !valid) return;
    setState(() => busy = true);
    try {
      await setup.portal.post('${setup.base}/members', {
        'name': name.text.trim(),
        'pin': pin.text,
        'role': 'cashier',
        'outlet_ids': [setup.outletId],
      });
      if (!mounted) return;
      setState(() {
        added.add(name.text.trim());
        name.clear();
        pin.clear();
      });
      await widget.session.people();
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  void finish() {
    if (busy) return;
    widget.session.ownerSetup?.portal.logout();
    widget.session.ownerSetup = null;
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: false,
    onPopInvokedWithResult: (didPop, _) {
      if (!didPop) finish();
    },
    child: Scaffold(
      appBar: AppBar(
        title: const Text('Tambah kasir'),
        actions: [TextButton(onPressed: finish, child: Text(added.isEmpty ? 'Lewati' : 'Selesai'))],
      ),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Text(
              'Kasir masuk di HP ini dengan nama dan PIN. Bisa juga ditambah nanti di Lainnya → Outlet & kasir.',
              style: TextStyle(color: context.palette.muted, fontSize: 15, height: 1.4),
            ),
            const SizedBox(height: 20),
            for (final n in added)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Panel(
                  padding: const EdgeInsets.all(12),
                  child: Row(
                    children: [
                      Avatar(n),
                      const SizedBox(width: 12),
                      Expanded(child: Text(n, style: T.strong)),
                      Icon(Icons.check_circle, color: context.palette.paid),
                    ],
                  ),
                ),
              ),
            const SizedBox(height: 8),
            const Text('Nama', style: T.strong),
            const SizedBox(height: 8),
            TextField(
              controller: name,
              textCapitalization: TextCapitalization.words,
              onChanged: (_) => setState(() {}),
              decoration: const InputDecoration(hintText: 'Dewi'),
            ),
            const SizedBox(height: 16),
            const Text('PIN (4–6 angka)', style: T.strong),
            const SizedBox(height: 8),
            TextField(
              controller: pin,
              keyboardType: TextInputType.number,
              maxLength: 6,
              obscureText: true,
              onChanged: (_) => setState(() {}),
              decoration: const InputDecoration(counterText: ''),
            ),
            const SizedBox(height: 8),
            Text('Beri tahu PIN ini ke kasir. Kasir bisa menggantinya nanti.', style: context.caption),
            const SizedBox(height: 20),
            OutlineBtn(
              label: 'Tambah kasir',
              icon: Icons.person_add_alt_1_outlined,
              onPressed: valid && !busy ? add : null,
            ),
            const SizedBox(height: 12),
            PrimaryButton(label: added.isEmpty ? 'Lewati, mulai jualan' : 'Selesai', onPressed: finish),
          ],
        ),
      ),
    ),
  );
}
