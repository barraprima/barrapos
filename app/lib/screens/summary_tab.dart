import 'package:flutter/material.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';
import 'home_shell.dart';

/// Ringkasan (owners and managers): today at this outlet, by method, the
/// last 7 days and petty cash.
class SummaryTab extends StatefulWidget {
  const SummaryTab({super.key, required this.session});
  final Session session;
  @override
  State<SummaryTab> createState() => SummaryTabState();
}

class SummaryTabState extends State<SummaryTab> {
  Map<String, dynamic>? data;
  bool loading = true;

  @override
  void initState() {
    super.initState();
    reload();
  }

  Future<void> reload() async {
    try {
      final d = await widget.session.call(() => widget.session.api.get('/summary/today'));
      if (mounted) setState(() => data = d);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => loading = false);
    }
  }

  static String methodLabel(String m) => switch (m) {
    'cash' => 'Tunai',
    'qris_dynamic' => 'QRIS nominal',
    'qris_static' => 'QRIS stiker',
    _ => m,
  };

  @override
  Widget build(BuildContext context) {
    final s = widget.session;
    final d = data;
    final methods = (d?['methods'] as List? ?? []).cast<Map<String, dynamic>>();
    final days = (d?['days'] as List? ?? []).cast<Map<String, dynamic>>();
    final maxDay = days.fold<int>(1, (a, x) => (x['gross'] as num).toInt() > a ? (x['gross'] as num).toInt() : a);
    const dayNames = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
    return Scaffold(
      appBar: homeBar(context, s, title: 'Ringkasan'),
      body: loading && d == null
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: reload,
              child: ListView(
                padding: const EdgeInsets.all(16),
                children: [
                  Panel(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('Penjualan hari ini · ${d?['count'] ?? 0} transaksi', style: T.caption),
                        const SizedBox(height: 6),
                        Amount(d?['gross'] as num? ?? 0, style: T.amountXL),
                      ],
                    ),
                  ),
                  const SectionLabel('Per metode'),
                  Panel(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                    child: methods.isEmpty
                        ? const Padding(
                            padding: EdgeInsets.symmetric(vertical: 12),
                            child: Text('Belum ada penjualan hari ini.', style: T.caption),
                          )
                        : Column(
                            children: [
                              for (final m in methods)
                                KV('${methodLabel('${m['method']}')} · ${m['count']}', rupiah(m['gross'] as num)),
                            ],
                          ),
                  ),
                  const SectionLabel('7 hari terakhir'),
                  Panel(
                    child: SizedBox(
                      height: 150,
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          for (final (i, x) in days.indexed)
                            Expanded(
                              child: Padding(
                                padding: const EdgeInsets.symmetric(horizontal: 4),
                                child: Column(
                                  mainAxisAlignment: MainAxisAlignment.end,
                                  children: [
                                    Flexible(
                                      child: FractionallySizedBox(
                                        heightFactor: ((x['gross'] as num).toInt() / maxDay).clamp(.02, 1.0),
                                        child: Container(
                                          decoration: BoxDecoration(
                                            color: i == days.length - 1 ? C.accent : C.surface2,
                                            borderRadius: BorderRadius.circular(6),
                                          ),
                                        ),
                                      ),
                                    ),
                                    const SizedBox(height: 6),
                                    Text(
                                      dayNames[(DateTime.tryParse('${x['business_day']}')?.weekday ?? 1) - 1],
                                      style: T.caption,
                                    ),
                                  ],
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                  const SectionLabel('Kas kecil hari ini'),
                  Panel(
                    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
                    child: Column(
                      children: [
                        KV('Kas masuk', rupiah(d?['petty_in'] as num? ?? 0)),
                        KV('Kas keluar', rupiah(d?['petty_out'] as num? ?? 0), color: C.problem),
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  const Text('Laporan lengkap semua outlet ada di portal.barraprima.com.', style: T.caption),
                ],
              ),
            ),
    );
  }
}
