import 'package:flutter/material.dart';

import '../../core/cart.dart';
import '../../core/format.dart';
import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// Pick variants and add-ons for an item. Returns the cart line.
Future<CartLine?> showOptionSheet(BuildContext context, Map<String, dynamic> item, {int? limit, Cart? cart}) =>
    showModalBottomSheet<CartLine>(
      context: context,
      isScrollControlled: true,
      backgroundColor: context.palette.surface,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(20))),
      builder: (_) => _OptionSheet(item: item, limit: limit, cart: cart),
    );

class _OptionSheet extends StatefulWidget {
  const _OptionSheet({required this.item, this.limit, this.cart});
  final Cart? cart;
  final int? limit;
  final Map<String, dynamic> item;
  @override
  State<_OptionSheet> createState() => _OptionSheetState();
}

class _OptionSheetState extends State<_OptionSheet> {
  final picked = <String, Set<String>>{}; // group id -> option ids
  int qty = 1;
  final note = TextEditingController();

  List<Map<String, dynamic>> get groups => (widget.item['option_groups'] as List).cast<Map<String, dynamic>>();

  int? remaining(Map<String, dynamic> o) {
    final n = o['sellable'] as int?;
    return n == null ? null : n - (widget.cart?.optionQty(o['id']) ?? 0);
  }

  bool soldOut(Map<String, dynamic> o) => (remaining(o) ?? 1) <= 0;

  @override
  void initState() {
    super.initState();
    for (final g in groups) {
      picked['${g['id']}'] = {};
      // Required single choice: preselect the first option.
      final opts = (g['options'] as List).cast<Map<String, dynamic>>();
      if ((g['min_select'] as num) >= 1 && (g['max_select'] as num) == 1 && opts.isNotEmpty) {
        final first = opts.where((o) => !soldOut(o)).firstOrNull;
        if (first != null) picked['${g['id']}']!.add(first['id']);
      }
    }
  }

  bool get valid => groups.every((g) {
    final n = picked['${g['id']}']!.length;
    return n >= (g['min_select'] as num) && n <= (g['max_select'] as num);
  });

  List<Map<String, dynamic>> chosen() => [
    for (final g in groups)
      for (final o in (g['options'] as List).cast<Map<String, dynamic>>())
        if (picked['${g['id']}']!.contains('${o['id']}')) {...o, 'group': g['name']},
  ];

  @override
  Widget build(BuildContext context) {
    int? limit = widget.limit;
    final available = Cart.remainingCombination(widget.item, chosen(), widget.cart);
    if (available != null && (limit == null || available < limit)) limit = available;
    for (final o in chosen()) {
      final n = remaining(o);
      if (n != null && (limit == null || n < limit)) limit = n;
    }
    final line = CartLine(item: widget.item, options: chosen(), qty: qty, note: note.text.trim());
    return Padding(
      padding: EdgeInsets.fromLTRB(16, 20, 16, 16 + MediaQuery.of(context).viewInsets.bottom),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('${widget.item['name']}', style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w700)),
          Text(rupiah(widget.item['price'] as num), style: TextStyle(color: context.palette.muted)),
          Flexible(
            child: ListView(
              shrinkWrap: true,
              children: [
                for (final g in groups) ...[
                  const SizedBox(height: 14),
                  Text(
                    '${g['name']}${(g['min_select'] as num) >= 1 ? ' (wajib)' : ' (opsional${(g['max_select'] as num) > 1 ? ', maks ${g['max_select']}' : ''})'}',
                    style: TextStyle(fontWeight: FontWeight.w700, color: context.palette.muted),
                  ),
                  Wrap(
                    spacing: 8,
                    runSpacing: 4,
                    children: [
                      for (final o in (g['options'] as List).cast<Map<String, dynamic>>())
                        FilterChip(
                          label: Text(
                            '${o['name']}${soldOut(o)
                                ? ' · Habis'
                                : remaining(o) == null
                                ? ''
                                : ' · Sisa ${remaining(o)}'}${(o['price_delta'] as num) != 0 ? ' +${rupiah(o['price_delta'] as num, symbol: false)}' : ''}',
                          ),
                          selected: picked['${g['id']}']!.contains('${o['id']}'),
                          showCheckmark: false,
                          selectedColor: context.accentSoft,
                          side: BorderSide(
                            color: picked['${g['id']}']!.contains('${o['id']}') ? context.accent : context.palette.line,
                          ),
                          onSelected: soldOut(o)
                              ? null
                              : (on) => setState(() {
                                  final set = picked['${g['id']}']!;
                                  if ((g['max_select'] as num) == 1) {
                                    set.clear();
                                    if (on) set.add('${o['id']}');
                                  } else if (on && set.length < (g['max_select'] as num)) {
                                    set.add('${o['id']}');
                                  } else {
                                    set.remove('${o['id']}');
                                  }
                                }),
                        ),
                    ],
                  ),
                ],
                const SizedBox(height: 14),
                TextField(
                  controller: note,
                  decoration: const InputDecoration(hintText: 'Catatan (opsional)'),
                  onChanged: (_) => setState(() {}),
                ),
              ],
            ),
          ),
          if (valid && limit != null && qty > limit)
            Text(
              limit <= 0 ? 'Kombinasi ini habis. Pilih opsi lain.' : 'Tersisa $limit porsi. Kurangi jumlah.',
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          const SizedBox(height: 14),
          Row(
            children: [
              IconButton.outlined(
                onPressed: qty > 1 ? () => setState(() => qty--) : null,
                icon: const Icon(Icons.remove),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 14),
                child: Text('$qty', style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w700)),
              ),
              IconButton.outlined(
                onPressed: limit != null && qty >= limit ? null : () => setState(() => qty++),
                icon: const Icon(Icons.add),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: PrimaryButton(
                  label: 'Tambah · ${rupiah(line.total)}',
                  onPressed: valid && (limit == null || qty <= limit) ? () => Navigator.pop(context, line) : null,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
