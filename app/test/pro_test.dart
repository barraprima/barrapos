import 'package:barrapos/core/cart.dart';
import 'package:barrapos/core/receipt.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('amount lines become custom order lines; append mode sends only lines', () {
    final kopi = {'id': 'itm_1', 'name': 'Kopi Susu', 'price': 22000};
    final cart = Cart()
      ..add(CartLine(item: kopi, options: []))
      ..add(CartLine.custom('Titipan kue', 15000));
    final lines = cart.toOrder()['lines'] as List;
    expect(lines[1], {'name': 'Titipan kue', 'amount': 15000, 'qty': 1, 'note': ''});
    expect(cart.subtotal, 37000);
    cart.startAppend('ord_1', 'Meja 4');
    expect(cart.lines, isEmpty);
    cart.add(CartLine(item: kopi, options: []));
    expect(cart.toAddLines().keys, containsAll(['client_request_id', 'lines']));
    cart.clear();
    expect(cart.appendTo, isNull);
  });

  test('preview totals match the server formula (mockup example)', () {
    final t = previewTotals(68000, 0, 500, 1000);
    expect(t.service, 3400);
    expect(t.tax, 7140);
    expect(t.total, 78540);
    expect(previewTotals(10001, 1, 0, 1000).total, 11000); // PB1 1000 on 10000
  });

  test('cart merges identical lines and prices options', () {
    final kopi = {'id': 'itm_1', 'name': 'Kopi Susu', 'price': 22000};
    final es = {'id': 'opt_es', 'name': 'Es', 'price_delta': 0};
    final shot = {'id': 'opt_shot', 'name': 'Extra shot', 'price_delta': 5000};
    final cart = Cart()
      ..add(CartLine(item: kopi, options: [es]))
      ..add(CartLine(item: kopi, options: [es]))
      ..add(CartLine(item: kopi, options: [es, shot]));
    expect(cart.lines.length, 2);
    expect(cart.count, 3);
    expect(cart.subtotal, 22000 * 2 + 27000);
    final first = cart.clientRequestId;
    cart.setDiscount(1000);
    expect(cart.clientRequestId == first, isFalse); // a changed cart is a new order
    expect(cart.toOrder()['lines'], hasLength(2));
  });

  test('receipt lines fit the paper width', () {
    final order = {
      'number': 'A-0142', 'type': 'dine_in', 'table_label': 'Meja 4', 'created_at': '2026-12-12T03:48:00Z',
      'subtotal': 68000, 'discount': 0, 'service': 3400, 'tax': 7140, 'total': 78540, 'service_rate_bp': 500, 'pb1_rate_bp': 1000,
      'lines': [
        {'qty': 2, 'name': 'Kopi Susu Senja', 'line_total': 44000, 'options': [{'name': 'Es'}, {'name': 'Less sugar'}]},
        {'qty': 1, 'name': 'Croissant', 'line_total': 24000, 'options': []},
      ],
      'payments': [{'method': 'qris', 'amount': 78540, 'issuer': 'dana'}],
    };
    final me = {'business_name': 'Kopi Senja', 'outlet_name': 'Tebet', 'npwpd': ''};
    final lines = receiptLines(order, me, cashier: 'Rina');
    expect(lines.every((l) => l.length <= 32), isTrue, reason: lines.join('\n'));
    expect(lines, contains('TOTAL                     78.540'));
    expect(lines, contains('Service 5%                 3.400'));
    expect(lines, contains('QRIS (DANA)               78.540'));
    expect(lines, contains('Meja 4'));
    final long = receiptLines(order, me, cashier: 'owner@stagingkopi.test');
    expect(long.every((l) => l.length <= 32), isTrue, reason: long.join('\n'));
    expect(long, contains('Kasir: owner@stagingkopi.test'));
  });
}
