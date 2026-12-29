import 'dart:async';

import 'package:flutter/material.dart';

import '../core/native.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

/// One device check: ok, or a problem with an optional fix.
class Check {
  Check(this.title, this.detail, this.ok, {this.fix, this.fixLabel = 'Perbaiki'});
  final String title, detail;
  final bool ok;
  final String? fix; // native method that opens the right settings page
  final String fixLabel;
}

/// Brands known to kill background apps unless autostart is allowed.
const _aggressive = {'xiaomi', 'redmi', 'poco', 'oppo', 'realme', 'vivo', 'huawei', 'honor', 'infinix', 'tecno'};

List<Check> healthChecks(Map<String, dynamic> h, String connection) {
  final vol = h['volume_pct'] as int? ?? 0;
  final brand = '${h['manufacturer'] ?? ''}'.toLowerCase();
  return [
    Check(
      'Terhubung ke server',
      connection == 'connected'
          ? 'Siap menerima pembayaran'
          : connection == 'connecting'
          ? 'Menyambung…'
          : 'Tidak terhubung. Cek internet HP.',
      connection == 'connected',
    ),
    Check(
      'Volume media',
      vol >= 50 ? '$vol%, tidak senyap' : '$vol%. Naikkan minimal 50%.',
      vol >= 50,
      fix: 'raiseVolume',
      fixLabel: 'Naikkan',
    ),
    Check('Mode Jangan Ganggu', h['dnd'] == true ? 'Aktif. Matikan supaya suara terdengar.' : 'Mati', h['dnd'] != true),
    Check(
      'Optimasi baterai',
      h['battery_opt_ignored'] == true ? 'Dikecualikan' : 'Aktif. Suara bisa mati saat HP terkunci.',
      h['battery_opt_ignored'] == true,
      fix: 'openBatterySettings',
    ),
    Check(
      'Notifikasi',
      h['notifications_enabled'] == true ? 'Diizinkan' : 'Diblokir',
      h['notifications_enabled'] == true,
      fix: 'openNotificationSettings',
    ),
    Check(
      'Output suara',
      h['bluetooth_audio'] == true ? 'Bluetooth tersambung. Suara bisa keluar di sana.' : 'Speaker HP',
      h['bluetooth_audio'] != true,
    ),
    if (_aggressive.contains(brand))
      Check(
        'Autostart (${h['manufacturer']})',
        'Izinkan BarraPOS berjalan otomatis di pengaturan aplikasi.',
        true,
        fix: 'openAppSettings',
        fixLabel: 'Buka',
      ),
  ];
}

List<Check> healthIssues(Map<String, dynamic> h, String connection) =>
    healthChecks(h, connection).where((c) => !c.ok).toList();

class HealthScreen extends StatefulWidget {
  const HealthScreen({super.key, required this.session});
  final Session session;
  @override
  State<HealthScreen> createState() => _HealthScreenState();
}

class _HealthScreenState extends State<HealthScreen> with WidgetsBindingObserver {
  Map<String, dynamic>? h;
  Timer? timer;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    load();
    timer = Timer.periodic(const Duration(seconds: 3), (_) => load());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    timer?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) load(); // back from a settings page
  }

  Future<void> load() async {
    final r = await Native.health();
    if (mounted) setState(() => h = r);
  }

  @override
  Widget build(BuildContext context) {
    if (h == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final checks = healthChecks(h!, widget.session.connection);
    final bad = checks.where((c) => !c.ok).length;
    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('Cek perangkat'),
            Text(
              '${h!['manufacturer']} ${h!['model']} · Android ${h!['android']}',
              style: TextStyle(fontSize: 14, color: context.palette.muted, fontWeight: FontWeight.w400),
            ),
          ],
        ),
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (bad > 0)
            Container(
              padding: const EdgeInsets.all(16),
              margin: const EdgeInsets.only(bottom: 12),
              decoration: BoxDecoration(
                color: context.palette.waitSoft,
                borderRadius: BorderRadius.circular(14),
                border: Border.all(color: context.palette.warnLine),
              ),
              child: Row(
                children: [
                  Icon(Icons.warning_amber_rounded, color: context.palette.wait, size: 30),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      '$bad pengaturan perlu diperbaiki',
                      style: TextStyle(color: context.palette.wait, fontSize: 17, fontWeight: FontWeight.w700),
                    ),
                  ),
                ],
              ),
            ),
          Panel(
            padding: EdgeInsets.zero,
            child: Column(
              children: [
                for (var i = 0; i < checks.length; i++) ...[
                  if (i > 0) Divider(height: 1, color: context.palette.line),
                  _CheckRow(checks[i], load),
                ],
              ],
            ),
          ),
          const SizedBox(height: 16),
          OutlineBtn(label: 'Tes suara', icon: Icons.volume_up_outlined, onPressed: () => Native.testSound(25000)),
          const SizedBox(height: 12),
          Text(
            'Taruh HP ini di meja kasir. Jangan dibawa pulang, supaya pembayaran tetap terdengar.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.palette.muted),
          ),
        ],
      ),
    );
  }
}

class _CheckRow extends StatelessWidget {
  const _CheckRow(this.c, this.onFixed);
  final Check c;
  final VoidCallback onFixed;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(16),
    child: Row(
      children: [
        CircleAvatar(
          radius: 20,
          backgroundColor: c.ok ? context.palette.paidSoft : context.palette.waitSoft,
          child: c.ok
              ? Icon(Icons.check_rounded, color: context.palette.paid)
              : Text(
                  '!',
                  style: TextStyle(color: context.palette.wait, fontWeight: FontWeight.w800, fontSize: 18),
                ),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(c.title, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
              Text(c.detail, style: TextStyle(color: context.palette.muted)),
            ],
          ),
        ),
        if (c.fix != null && (!c.ok || c.fixLabel == 'Buka'))
          FilledButton(
            style: c.ok ? FilledButton.styleFrom(backgroundColor: context.palette.field, foregroundColor: context.palette.ink) : null,
            onPressed: () async {
              await Native.open(c.fix!);
              onFixed();
            },
            child: Text(c.fixLabel),
          ),
      ],
    ),
  );
}
