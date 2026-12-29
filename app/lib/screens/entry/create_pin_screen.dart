import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';
import 'add_cashier_screen.dart';
import 'pin_pad.dart';

/// "Buat PIN": 4 to 6 digits, entered twice. After the owner's first run,
/// "Tambah kasir" follows.
class CreatePinScreen extends StatefulWidget {
  const CreatePinScreen({super.key, required this.session});
  final Session session;
  @override
  State<CreatePinScreen> createState() => _CreatePinScreenState();
}

class _CreatePinScreenState extends State<CreatePinScreen> {
  String? first, error;
  bool busy = false;
  final pad = GlobalKey<PinPadState>();

  Future<void> done(String pin) async {
    if (first == null) {
      setState(() {
        first = pin;
        error = null;
      });
      pad.currentState?.clear();
      return;
    }
    if (pin != first) {
      setState(() {
        first = null;
        error = 'PIN tidak sama. Ulangi.';
      });
      return;
    }
    setState(() => busy = true);
    try {
      final s = widget.session;
      if (s.ownerSetup != null && mounted) {
        await s.setPinOnly(pin);
        if (!mounted) return;
        await Navigator.of(context).push(MaterialPageRoute(builder: (_) => AddCashierScreen(session: s)));
        await s.refreshShift();
      } else {
        await s.setPin(pin);
      }
    } catch (e) {
      if (mounted) showError(context, e);
      setState(() => first = null);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      actions: [TextButton(onPressed: widget.session.switchPerson, child: const Text('Keluar'))],
    ),
    body: SafeArea(
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(first == null ? 'Buat PIN' : 'Ulangi PIN', style: T.amountL),
                const SizedBox(height: 8),
                Text(
                  'Halo ${widget.session.staffName ?? ''}. PIN 4–6 angka dipakai untuk ganti kasir di HP ini, tanpa email.',
                  style: TextStyle(color: context.palette.muted, fontSize: 15, height: 1.4),
                ),
                const Spacer(),
                PinPad(key: pad, error: error, busy: busy, onDone: done, button: first == null ? 'Lanjut' : 'Simpan PIN'),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}
