import 'format.dart';

/// Plain-text receipt for the thermal printer (32 or 48 columns) and for
/// sharing on WhatsApp. One function so both always match.
List<String> receiptLines(Map<String, dynamic> order, Map<String, dynamic> me, {String cashier = '', int width = 32}) {
  String rp(num v) => rupiah(v, symbol: false);
  /// Left and right on one line, or on two lines when they do not fit.
  String lr(String l, String r) {
    final space = width - l.length - r.length;
    if (space >= 1) return l + ' ' * space + r;
    final left = l.length > width ? l.substring(0, width) : l;
    return '$left\n${' ' * (width - r.length).clamp(0, width)}$r';
  }

  String center(String s) => s.length >= width ? s : ' ' * ((width - s.length) ~/ 2) + s;
  final dash = '-' * width;
  final at = DateTime.tryParse('${order['paid_at'] ?? order['created_at']}') ?? DateTime.now();
  final out = <String>[
    center('${me['business_name'] ?? ''}'.toUpperCase()),
    center('${me['outlet_name'] ?? ''}'),
    if ('${me['address'] ?? ''}'.isNotEmpty) center('${me['address']}'),
    dash,
    lr('No. ${order['number']}', fullTime(at).replaceAll(RegExp(r':\d\d$'), '')),
    if (cashier.isNotEmpty) lr('Kasir: $cashier', order['type'] == 'take_away' ? 'Bawa pulang' : 'Makan di sini'),
    if ('${order['table_label'] ?? ''}'.isNotEmpty)
      '${order['table_label']}'.toLowerCase().startsWith('meja') ? '${order['table_label']}' : 'Meja: ${order['table_label']}',
    dash,
  ];
  for (final l in (order['lines'] as List? ?? []).cast<Map<String, dynamic>>()) {
    out.add(lr('${l['qty']}x ${l['name']}', rp(l['line_total'] as num)));
    final opts = (l['options'] as List? ?? []).map((o) => o['name']).join(', ');
    if (opts.isNotEmpty) out.add('   $opts');
    if ('${l['note'] ?? ''}'.isNotEmpty) out.add('   ${l['note']}');
  }
  out.add(dash);
  out.add(lr('Subtotal', rp(order['subtotal'] as num)));
  if ((order['discount'] as num? ?? 0) > 0) out.add(lr('Diskon', '-${rp(order['discount'] as num)}'));
  if ((order['service'] as num? ?? 0) > 0) {
    out.add(lr('Service ${_pct(order['service_rate_bp'])}', rp(order['service'] as num)));
  }
  if ((order['tax'] as num? ?? 0) > 0) out.add(lr('PB1 ${_pct(order['pb1_rate_bp'])}', rp(order['tax'] as num)));
  out.add(lr('TOTAL', rp(order['total'] as num)));
  for (final p in (order['payments'] as List? ?? []).cast<Map<String, dynamic>>()) {
    if (p['method'] == 'cash') {
      out.add(lr('Tunai', rp((p['tendered'] ?? p['amount']) as num)));
      if ((p['change'] as num? ?? 0) > 0) out.add(lr('Kembali', rp(p['change'] as num)));
    } else {
      out.add(lr('QRIS (${issuerLabel('${p['issuer'] ?? ''}')})', rp(p['amount'] as num)));
    }
  }
  out.add(dash);
  if ('${me['npwpd'] ?? ''}'.isNotEmpty) out.add(center('NPWPD ${me['npwpd']}'));
  out.add(center('Terima kasih'));
  return out.expand((l) => l.split('\n')).toList();
}

String _pct(Object? bp) {
  final v = (bp as num? ?? 0) / 100;
  return '${v == v.roundToDouble() ? v.toInt() : v}%';
}
