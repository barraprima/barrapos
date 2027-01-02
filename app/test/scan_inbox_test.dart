import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/pro/orders_tab.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _Inbox extends Api {
  String? decision;
  @override
  Future<Map<String, dynamic>> get(String path) async => {
    'requests': [
      if (decision == null)
        <String, dynamic>{
          'id': 'r',
          'table_label': 'Bar',
          'customer_name': 'Dina',
          'total': 20000,
          'lines': [
            {
              'qty': 1,
              'name': 'Latte',
              'options': [
                {'name': 'Oat'},
              ],
            },
          ],
        },
    ],
  };
  @override
  Future<Map<String, dynamic>> post(String path, [Object? body]) async {
    decision = path;
    return {};
  }
}

class _Staff extends Session {
  final fake = _Inbox();
  @override
  Api get api => fake;
}

void main() {
  testWidgets('cashier can review a guest order and reject it', (tester) async {
    final staff = _Staff();
    await tester.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: OrdersTab(session: staff),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('QR (1)'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Oat'), findsOneWidget);
    await tester.tap(find.text('Tolak'));
    await tester.pumpAndSettle();
    expect(staff.fake.decision, '/scan-requests/r/reject');
    expect(find.textContaining('Belum ada pesanan QR'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });
}
