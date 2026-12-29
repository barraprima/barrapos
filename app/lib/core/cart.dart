import 'dart:math';

import 'package:flutter/foundation.dart';

/// Menu as returned by GET /v1/app/menu.
class MenuData {
  MenuData(Map<String, dynamic> m)
    : version = '${m['version'] ?? ''}',
      categories = (m['categories'] as List? ?? []).cast<Map<String, dynamic>>(),
      items = (m['items'] as List? ?? []).cast<Map<String, dynamic>>();
  final String version;
  final List<Map<String, dynamic>> categories;
  final List<Map<String, dynamic>> items;
}

class CartLine {
  CartLine({required this.item, required this.options, this.qty = 1, this.note = ''});

  /// A "Nominal" line: a name and an amount, no menu item.
  CartLine.custom(String name, int amount, {this.note = ''})
    : item = {'name': name, 'price': amount},
      options = [],
      qty = 1;
  final Map<String, dynamic> item;
  bool get custom => item['id'] == null;

  /// Chosen options: {id, name, price_delta, group}.
  final List<Map<String, dynamic>> options;
  int qty;
  String note;

  String get key =>
      '${item['id'] ?? 'custom:${item['name']}:${item['price']}'}|${options.map((o) => o['id']).join(',')}|$note';
  int get unitPrice =>
      (item['price'] as num).toInt() + options.fold(0, (a, o) => a + (o['price_delta'] as num).toInt());
  int get total => unitPrice * qty;
  String get optionText => options.map((o) => o['name']).join(', ');
}

/// The cashier's cart. Totals here are a preview with the same formula as
/// the server; the server's order total is what gets paid.
class Cart extends ChangeNotifier {
  final lines = <CartLine>[];
  String type = 'dine_in';
  String table = '';
  int discount = 0;

  /// Set when adding items to an open bill ("Tambah" on a table).
  ({String id, String label})? appendTo;
  String clientRequestId = _newId();

  static String _newId() => '${DateTime.now().microsecondsSinceEpoch}-${Random().nextInt(1 << 32)}';

  int get count => lines.fold(0, (a, l) => a + l.qty);
  int get subtotal => lines.fold(0, (a, l) => a + l.total);
  int qtyOf(String itemId) => lines.where((l) => l.item['id'] == itemId).fold(0, (a, l) => a + l.qty);

  static String _choiceKey(List<Map<String, dynamic>> options) =>
      (options.map((o) => o['id'] as String).toList()..sort()).join(',');

  static int? remainingCombination(Map<String, dynamic> item, List<Map<String, dynamic>> options, Cart? cart) {
    final limits = item['choice_limits'] as Map?;
    if (limits == null) return null;
    final key = _choiceKey(options);
    final limit = limits[key] as int? ?? 0;
    if (limit < 0) return null;
    final used =
        cart?.lines
            .where((line) => line.item['id'] == item['id'] && _choiceKey(line.options) == key)
            .fold<int>(0, (n, line) => n + line.qty) ??
        0;
    return limit - used;
  }

  int optionQty(String id) => lines.where((l) => l.options.any((o) => o['id'] == id)).fold(0, (a, l) => a + l.qty);

  void add(CartLine line) {
    final same = lines.where((l) => l.key == line.key);
    if (same.isNotEmpty) {
      same.first.qty += line.qty;
    } else {
      lines.add(line);
    }
    _changed();
  }

  void setQty(CartLine line, int qty) {
    if (qty <= 0) {
      lines.remove(line);
    } else {
      line.qty = qty;
    }
    if (discount > subtotal) discount = subtotal;
    _changed();
  }

  void setDiscount(int v) {
    discount = v.clamp(0, subtotal);
    _changed();
  }

  void setType(String t) {
    type = t;
    _changed();
  }

  void setTable(String t) {
    table = t;
    _changed();
  }

  void clear() {
    lines.clear();
    discount = 0;
    table = '';
    type = 'dine_in';
    appendTo = null;
    clientRequestId = _newId();
    notifyListeners();
  }

  void startAppend(String orderId, String label) {
    lines.clear();
    discount = 0;
    appendTo = (id: orderId, label: label);
    _changed();
  }

  /// Any change makes a new order: a retry of the same cart reuses the id.
  void _changed() {
    clientRequestId = _newId();
    notifyListeners();
  }

  List<Map<String, dynamic>> get lineRequests => [
    for (final l in lines)
      l.custom
          ? {'name': l.item['name'], 'amount': l.item['price'], 'qty': l.qty, 'note': l.note}
          : {
              'item_id': l.item['id'],
              'qty': l.qty,
              'option_ids': [for (final o in l.options) o['id']],
              'note': l.note,
            },
  ];

  Map<String, dynamic> toOrder({bool sendToKitchen = false}) => {
    'client_request_id': clientRequestId,
    'send_to_kitchen': sendToKitchen,
    'type': type,
    'table_label': table,
    'discount': discount,
    'lines': lineRequests,
  };

  Map<String, dynamic> toAddLines() => {'client_request_id': clientRequestId, 'lines': lineRequests};
}

/// Same rounding as the server: service on (subtotal - discount), PB1 on
/// that plus service, each rounded half up. Rates in basis points.
({int service, int tax, int total}) previewTotals(int subtotal, int discount, int serviceBp, int pb1Bp) {
  int round(int v, int bp) => (v * bp + 5000) ~/ 10000;
  final base = subtotal - discount;
  final service = round(base, serviceBp);
  final tax = round(base + service, pb1Bp);
  return (service: service, tax: tax, total: base + service + tax);
}
