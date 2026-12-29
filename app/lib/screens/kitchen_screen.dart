import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

const _statusLabel = {'new': 'Baru', 'cooking': 'Dimasak', 'ready': 'Siap'};
const _next = {'new': 'cooking', 'cooking': 'ready', 'ready': 'served'};
const _prev = {'cooking': 'new', 'ready': 'cooking', 'served': 'ready'};
const _action = {'new': 'Mulai masak', 'cooking': 'Siap', 'ready': 'Sudah diantar'};

/// Kitchen screen: a device in kitchen mode. Tickets arrive when an open
/// bill is saved, items are added, or a pay-first order is paid. Tap to
/// move a ticket on; long-press to undo one step. No money, no sign-in.
class KitchenScreen extends StatefulWidget {
  const KitchenScreen({super.key, required this.session});
  final Session session;
  @override
  State<KitchenScreen> createState() => _KitchenScreenState();
}

class _KitchenScreenState extends State<KitchenScreen> {
  List<Map<String, dynamic>> tickets = [];
  final seen = <String>{};
  bool first = true, offline = false;
  Timer? poll, clock;

  Session get s => widget.session;

  @override
  void initState() {
    super.initState();
    load();
    poll = Timer.periodic(const Duration(seconds: 5), (_) => load());
    clock = Timer.periodic(const Duration(seconds: 30), (_) => setState(() {}));
  }

  @override
  void dispose() {
    poll?.cancel();
    clock?.cancel();
    super.dispose();
  }

  static String key(Map t) => '${t['order_id']}/${t['batch']}';

  Future<void> load() async {
    try {
      final r = await s.call(() => s.api.get('/kitchen/tickets'));
      final list = (r['tickets'] as List? ?? []).cast<Map<String, dynamic>>();
      final fresh = list.where((t) => t['status'] == 'new' && !seen.contains(key(t))).isNotEmpty;
      seen.addAll(list.map(key));
      if (fresh && !first) {
        SystemSound.play(SystemSoundType.alert);
        HapticFeedback.heavyImpact();
      }
      if (mounted) {
        setState(() {
          tickets = list;
          offline = false;
          first = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => offline = true);
    }
  }

  Future<void> move(Map<String, dynamic> t, String status) async {
    try {
      await s.call(() => s.api.post('/kitchen/tickets/${t['order_id']}/${t['batch']}/status', {'status': status}));
      await load();
    } catch (e) {
      if (mounted) showError(context, e);
    }
  }

  Future<void> menu() async {
    final unpair = await showSheet<bool>(
      context,
      title: 'Layar dapur',
      builder: (c) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text('${s.outletLabel} · ${s.me['device_name'] ?? ''}', style: context.caption),
          const SizedBox(height: 16),
          OutlineBtn(label: 'Lepas layar ini dari outlet', color: context.palette.problem, onPressed: () => Navigator.pop(c, true)),
        ],
      ),
    );
    if (unpair == true) await s.unpair();
  }

  @override
  Widget build(BuildContext context) {
    final active = tickets.where((t) => t['status'] != 'served').toList();
    final wide = MediaQuery.of(context).size.width >= 900;
    final columns = ['new', 'cooking', 'ready'];
    return Scaffold(
      backgroundColor: context.palette.navyInk,
      appBar: AppBar(
        backgroundColor: context.palette.navyInk,
        foregroundColor: Colors.white,
        title: Text('Dapur · ${s.me['outlet_name'] ?? ''}', style: T.heading.copyWith(color: Colors.white)),
        actions: [
          if (offline)
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: Center(child: Text('Terputus', style: TextStyle(color: context.accent, fontWeight: FontWeight.w600))),
            ),
          IconButton(onPressed: menu, icon: const Icon(Icons.more_vert)),
        ],
      ),
      body: active.isEmpty
          ? Center(
              child: Text(
                first ? 'Memuat…' : 'Belum ada pesanan. Pesanan baru berbunyi di sini.',
                style: T.body.copyWith(color: context.palette.faint),
              ),
            )
          : wide
          ? Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final c in columns)
                  Expanded(
                    child: Column(
                      children: [
                        Padding(
                          padding: const EdgeInsets.all(12),
                          child: Text(
                            '${_statusLabel[c]} · ${active.where((t) => t['status'] == c).length}',
                            style: context.sectionLabel.copyWith(color: context.palette.faint),
                          ),
                        ),
                        Expanded(
                          child: ListView(
                            padding: const EdgeInsets.fromLTRB(8, 0, 8, 16),
                            children: [
                              for (final t in active.where((t) => t['status'] == c))
                                _TicketCard(t, onTap: move, onUndo: move),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
              ],
            )
          : ListView(
              padding: const EdgeInsets.all(12),
              children: [for (final t in active) _TicketCard(t, onTap: move, onUndo: move)],
            ),
    );
  }
}

class _TicketCard extends StatelessWidget {
  const _TicketCard(this.t, {required this.onTap, required this.onUndo});
  final Map<String, dynamic> t;
  final Future<void> Function(Map<String, dynamic>, String) onTap, onUndo;

  @override
  Widget build(BuildContext context) {
    final status = '${t['status']}';
    final sent = DateTime.parse('${t['sent_at']}');
    final mins = DateTime.now().difference(sent).inMinutes;
    final late = status != 'ready' && mins >= 20;
    final slow = status != 'ready' && mins >= 10;
    final table = '${t['table_label'] ?? ''}';
    final where = table.isNotEmpty ? table : (t['type'] == 'take_away' ? 'Bawa pulang' : 'Tanpa meja');
    final batch = (t['batch'] as num).toInt();
    final lines = (t['lines'] as List? ?? []).cast<Map<String, dynamic>>();
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Material(
        color: status == 'ready' ? context.palette.paidSoft : context.palette.surface,
        borderRadius: BorderRadius.circular(14),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onLongPress: _prev[status] == null ? null : () => onUndo(t, _prev[status]!),
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    Expanded(child: Text(where, style: T.title)),
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                      decoration: BoxDecoration(
                        color: late ? context.palette.problemSoft : (slow ? context.palette.waitSoft : context.palette.field),
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: Text(
                        '$mins mnt',
                        style: TextStyle(
                          fontWeight: FontWeight.w700,
                          color: late ? context.palette.problem : (slow ? context.palette.wait : context.palette.muted),
                        ),
                      ),
                    ),
                  ],
                ),
                Text(
                  '${t['number']}${batch > 1 ? ' · Tambahan $batch' : ''} · ${hm(sent)}',
                  style: T.caption.copyWith(color: batch > 1 ? context.accentDeep : context.palette.muted),
                ),
                const Divider(height: 20),
                for (final l in lines)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        SizedBox(width: 40, child: Text('${l['qty']}×', style: T.heading)),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text('${l['name']}', style: T.heading),
                              for (final o in (l['options'] as List? ?? [])) Text('• ${o['name']}', style: T.body),
                              if ('${l['note'] ?? ''}'.isNotEmpty)
                                Text('“${l['note']}”', style: T.strong.copyWith(color: context.accentDeep)),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                const SizedBox(height: 4),
                SizedBox(
                  height: 52,
                  child: FilledButton(
                    style: FilledButton.styleFrom(backgroundColor: status == 'new' ? context.accent : (status == 'cooking' ? context.palette.navyInk : const Color(0xFF15803D))),
                    onPressed: () => onTap(t, _next[status]!),
                    child: Text(_action[status] ?? ''),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
