import 'package:flutter/material.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Pairing with a code: kitchen screens, or a phone set up from the portal.
class PairScreen extends StatefulWidget {
  const PairScreen({super.key, required this.session});
  final Session session;
  @override
  State<PairScreen> createState() => _PairScreenState();
}

class _PairScreenState extends State<PairScreen> {
  final code = TextEditingController();
  final name = TextEditingController(text: 'HP kasir 1');
  bool busy = false;

  Future<void> submit() async {
    if (code.text.trim().length < 6) return;
    setState(() => busy = true);
    try {
      await widget.session.pair(code.text, name.text.trim());
      if (mounted && Navigator.of(context).canPop()) Navigator.of(context).pop();
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: Navigator.of(context).canPop() ? AppBar(title: const Text('Pasang dengan kode')) : null,
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(24),
        children: [
          const SizedBox(height: 32),
          Align(
            alignment: Alignment.centerLeft,
            child: Container(
              width: 64,
              height: 64,
              decoration: BoxDecoration(color: context.accentSoft, borderRadius: BorderRadius.circular(16)),
              child: Icon(Icons.volume_up_rounded, color: context.accent, size: 34),
            ),
          ),
          const SizedBox(height: 20),
          const Text('Pasangkan HP ini', style: TextStyle(fontSize: 28, fontWeight: FontWeight.w800)),
          const SizedBox(height: 8),
          Text(
            'Untuk layar dapur: di HP kasir, pemilik membuka Lainnya → Pasang layar dapur. Masukkan kode 8 huruf yang muncul.',
            style: TextStyle(fontSize: 16, color: context.palette.muted, height: 1.4),
          ),
          const SizedBox(height: 28),
          const Text('Kode pasangan', style: TextStyle(fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          TextField(
            controller: code,
            textCapitalization: TextCapitalization.characters,
            maxLength: 8,
            style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w700, letterSpacing: 6),
            decoration: const InputDecoration(hintText: 'ABCD2345', counterText: ''),
            onSubmitted: (_) => submit(),
          ),
          const SizedBox(height: 16),
          const Text('Nama HP', style: TextStyle(fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          TextField(
            controller: name,
            decoration: const InputDecoration(hintText: 'mis. HP kasir 1'),
          ),
          const SizedBox(height: 28),
          PrimaryButton(label: 'Pasangkan', busy: busy, onPressed: submit),
        ],
      ),
    ),
  );
}
