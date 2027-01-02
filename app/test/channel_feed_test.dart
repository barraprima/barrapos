import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/feed_tab.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _FeedApi extends Api {
  @override
  Future<Map<String, dynamic>> get(String path) async => {
    'entries': [
      for (final (method, amount, note) in [('cash', 10000, 'A1'), ('qris_dynamic', 25000, 'A2'), ('qris_static', 12000, 'A3')])
        <String, dynamic>{'method': method, 'amount': amount, 'note': note, 'occurred_at': '2026-12-31T03:01:00Z'},
    ],
  };
}

class _Cashier extends Session {
  final fake = _FeedApi();
  @override
  Api get api => fake;
}

void main() {
  testWidgets('filters method then channel without changing shift totals', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: FeedTab(session: _Cashier(), embedded: true),
      ),
    );
    await tester.pumpAndSettle();
    for (final (choice, visible) in [
      ('QR Payment', ['A2', 'A3']),
      ('QRIS Static', ['A3']),
      ('QRIS', ['A2']),
      ('Cash', ['A1']),
      ('Semua', ['A1', 'A2', 'A3']),
    ]) {
      await tester.tap(find.text(choice));
      await tester.pumpAndSettle();
      for (final note in ['A1', 'A2', 'A3']) {
        expect(find.text(note), visible.contains(note) ? findsOneWidget : findsNothing);
      }
      expect(find.text('Total shift · 3 transaksi'), findsOneWidget);
    }
  });
}
