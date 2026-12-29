import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/native.dart';
import '../../core/session.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// Printer: pick a paired Bluetooth printer, paper width, auto-print.
class PrinterScreen extends StatefulWidget {
  const PrinterScreen({super.key, required this.session});
  final Session session;
  @override
  State<PrinterScreen> createState() => _PrinterScreenState();
}

class _PrinterScreenState extends State<PrinterScreen> {
  Map<String, dynamic>? status;
  List<Map<String, dynamic>>? devices;
  String? error;
  bool printing = false;

  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    final st = await Native.printerStatus();
    setState(() => status = st);
    try {
      final d = await Native.bondedPrinters();
      setState(() {
        devices = d;
        error = null;
      });
    } on PlatformException catch (e) {
      setState(
        () => error = switch (e.code) {
          'permission' => 'Izinkan akses Bluetooth, lalu ketuk Muat ulang.',
          _ =>
            e.message == 'bluetooth off'
                ? 'Bluetooth mati. Nyalakan Bluetooth HP.'
                : 'Bluetooth tidak tersedia: ${e.message}',
        },
      );
    }
  }

  Future<void> pick(Map<String, dynamic> d) async {
    await Native.setPrinter('${d['address']}', '${d['name']}', (status?['width'] as int?) ?? 32);
    await load();
  }

  Future<void> setWidth(int w) async {
    await Native.setPrinter('${status?['address'] ?? ''}', '${status?['name'] ?? ''}', w);
    await load();
  }

  Future<void> test() async {
    setState(() => printing = true);
    try {
      final w = await Native.printerWidth();
      await Native.printReceipt([
        widget.session.outletLabel,
        '-' * w,
        'Tes printer BarraPOS',
        'Lebar kertas: $w karakter',
        '-' * w,
        'Terima kasih',
      ]);
    } on PlatformException catch (e) {
      if (mounted) showError(context, 'Gagal mencetak: ${e.message}. Pastikan printer menyala dan dekat.');
    } finally {
      if (mounted) setState(() => printing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final current = '${status?['address'] ?? ''}';
    return Scaffold(
      appBar: AppBar(title: const Text('Printer')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          const SectionLabel('Printer Bluetooth'),
          Text(
            'Pasangkan printer dulu di Pengaturan Bluetooth HP, lalu pilih di sini.',
            style: TextStyle(color: context.palette.muted),
          ),
          const SizedBox(height: 10),
          if (error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Text(error!, style: TextStyle(color: context.palette.wait)),
            ),
          Panel(
            padding: EdgeInsets.zero,
            child: Column(
              children: [
                if (devices == null && error == null)
                  const Padding(padding: EdgeInsets.all(16), child: CircularProgressIndicator()),
                if (devices != null && devices!.isEmpty)
                  Padding(
                    padding: EdgeInsets.all(16),
                    child: Text('Belum ada perangkat Bluetooth yang dipasangkan.', style: TextStyle(color: context.palette.muted)),
                  ),
                for (final d in devices ?? [])
                  ListTile(
                    leading: const Icon(Icons.print_outlined),
                    title: Text('${d['name']}'),
                    subtitle: Text('${d['address']}'),
                    trailing: d['address'] == current ? Icon(Icons.check_circle, color: context.palette.paid) : null,
                    onTap: () => pick(d),
                  ),
              ],
            ),
          ),
          TextButton.icon(onPressed: load, icon: const Icon(Icons.refresh), label: const Text('Muat ulang')),
          const SectionLabel('Lebar kertas'),
          SegmentedButton<int>(
            segments: const [
              ButtonSegment(value: 32, label: Text('58 mm')),
              ButtonSegment(value: 48, label: Text('80 mm')),
            ],
            selected: {(status?['width'] as int?) ?? 32},
            showSelectedIcon: false,
            onSelectionChanged: (v) => setWidth(v.first),
          ),
          const SectionLabel('Cetak otomatis'),
          ListenableBuilder(
            listenable: s,
            builder: (context, _) => Panel(
              padding: EdgeInsets.zero,
              child: SwitchListTile(
                title: const Text('Cetak struk setelah lunas'),
                subtitle: const Text('Tanpa perlu menekan Cetak'),
                value: s.autoPrint,
                onChanged: s.setAutoPrint,
              ),
            ),
          ),
          const SizedBox(height: 20),
          OutlineBtn(
            label: printing ? 'Mencetak…' : 'Tes cetak',
            icon: Icons.print,
            onPressed: current.isEmpty || printing ? null : test,
          ),
        ],
      ),
    );
  }
}
