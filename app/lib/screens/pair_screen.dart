import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Pairing with a code: kitchen screens, or a phone set up from the portal.
class PairScreen extends StatefulWidget {
  const PairScreen({super.key, required this.session, this.kitchen = false});
  final bool kitchen;
  final Session session;
  @override
  State<PairScreen> createState() => _PairScreenState();
}

class _PairScreenState extends State<PairScreen> {
  final code = TextEditingController();
  late final name = TextEditingController(text: widget.kitchen ? 'Layar dapur' : 'HP kasir');
  @override
  void dispose() {
    code.dispose();
    name.dispose();
    super.dispose();
  }

  bool busy = false;

  Future<void> submit() async {
    if (busy) return;
    final value = code.text.toUpperCase().replaceAll(RegExp(r'[\s-]'), '');
    if (!RegExp(r'^[A-HJ-NP-Z2-9]{8}$').hasMatch(value)) return showError(context, 'Isi 8 karakter kode pemasangan.');
    if (name.text.trim().isEmpty) return showError(context, 'Isi nama perangkat.');
    setState(() => busy = true);
    try {
      await widget.session.pair(value, name.text.trim());
      if (mounted) Navigator.of(context).popUntil((r) => r.isFirst);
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
              child: Icon(
                widget.kitchen ? Icons.soup_kitchen_outlined : Icons.point_of_sale_outlined,
                color: context.accent,
                size: 34,
              ),
            ),
          ),
          const SizedBox(height: 20),
          Text(
            widget.kitchen ? 'Pasang layar dapur' : 'Pasang HP kasir',
            style: const TextStyle(fontSize: 28, fontWeight: FontWeight.w800),
          ),
          const SizedBox(height: 8),
          Text(
            widget.kitchen
                ? 'Di HP kasir, buka Lainnya → Pasang layar dapur. Masukkan kode yang muncul.'
                : 'Minta pemilik membuka Kelola usaha → Outlet → Kode HP kasir. Setelah terpasang, pilih nama dan masukkan PIN.',
            style: TextStyle(fontSize: 16, color: context.palette.muted, height: 1.4),
          ),
          const SizedBox(height: 28),
          const Text('Kode pasangan', style: TextStyle(fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          TextField(
            controller: code,
            textCapitalization: TextCapitalization.characters,
            inputFormatters: [FilteringTextInputFormatter.deny(RegExp(r'[\s-]'))],
            autocorrect: false,
            enableSuggestions: false,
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
