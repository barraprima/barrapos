import 'package:flutter/material.dart';

import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// Cashier sign-in: pick your name, then enter your PIN (4–6 digits).
class StaffScreen extends StatefulWidget {
  const StaffScreen({super.key, required this.session});
  final Session session;
  @override
  State<StaffScreen> createState() => _StaffScreenState();
}

class _StaffScreenState extends State<StaffScreen> {
  List<Map<String, dynamic>>? roster;
  Map<String, dynamic>? picked;
  String pin = '';
  bool busy = false;
  String? error;

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    try {
      final r = await widget.session.roster();
      setState(() => roster = r);
    } catch (e) {
      if (mounted) setState(() => error = 'Gagal memuat daftar kasir. Tarik untuk coba lagi.');
    }
  }

  Future<void> key(String k) async {
    if (busy) return;
    setState(() {
      error = null;
      if (k == '<') {
        if (pin.isNotEmpty) pin = pin.substring(0, pin.length - 1);
      } else if (pin.length < 6) {
        pin += k;
      }
    });
  }

  Future<void> submit() async {
    if (pin.length < 4) return;
    setState(() => busy = true);
    try {
      await widget.session.signIn('${picked!['id']}', pin);
    } catch (e) {
      if (mounted) {
        setState(() => pin = '');
        showError(context, e);
      }
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    return Scaffold(
      appBar: AppBar(
        leading: picked == null
            ? null
            : BackButton(
                onPressed: () => setState(() {
                  picked = null;
                  pin = '';
                }),
              ),
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(picked == null ? 'Siapa yang bertugas?' : 'Halo, ${picked!['name']}'),
            Text(
              s.outletLabel,
              style: const TextStyle(fontSize: 14, color: C.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
      ),
      body: SafeArea(child: picked == null ? names() : pinPad()),
    );
  }

  Widget names() {
    if (roster == null) {
      return error == null
          ? const Center(child: CircularProgressIndicator())
          : Center(
              child: TextButton(onPressed: load, child: Text(error!)),
            );
    }
    if (roster!.isEmpty) {
      return const Padding(
        padding: EdgeInsets.all(24),
        child: Text(
          'Belum ada kasir untuk outlet ini. Tambahkan kasir di portal pemilik.',
          style: TextStyle(fontSize: 16, color: C.muted),
        ),
      );
    }
    return RefreshIndicator(
      onRefresh: load,
      child: GridView.count(
        padding: const EdgeInsets.all(16),
        crossAxisCount: 2,
        mainAxisSpacing: 12,
        crossAxisSpacing: 12,
        childAspectRatio: 1.6,
        children: [
          for (final m in roster!)
            InkWell(
              borderRadius: BorderRadius.circular(16),
              onTap: () => setState(() => picked = m),
              child: Panel(
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    CircleAvatar(
                      backgroundColor: C.blueSoft,
                      child: Text(
                        '${m['name']}'.characters.first.toUpperCase(),
                        style: const TextStyle(color: C.blue, fontWeight: FontWeight.w700),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text('${m['name']}', style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget pinPad() => Padding(
    padding: const EdgeInsets.all(16),
    child: Column(
      children: [
        const SizedBox(height: 24),
        const Text('Masukkan PIN', style: TextStyle(fontSize: 16, color: C.muted)),
        const SizedBox(height: 16),
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            for (var i = 0; i < 6; i++)
              Container(
                margin: const EdgeInsets.all(8),
                width: 16,
                height: 16,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: i < pin.length ? C.ink : Colors.transparent,
                  border: Border.all(color: i < 4 ? C.muted : C.line, width: 2),
                ),
              ),
          ],
        ),
        const Spacer(),
        Keypad(thousands: false, onKey: key),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: PrimaryButton(label: 'Masuk', busy: busy, onPressed: pin.length >= 4 ? submit : null),
        ),
      ],
    ),
  );
}
