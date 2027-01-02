import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/pro/pay.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _Session extends Session {
  @override
  Future<void> refreshMe() async {}
}

void main() {
  for (final (cash, qr) in [(true, false), (false, true), (true, true), (false, false)]) {
    testWidgets('cash $cash, QRIS $qr', (tester) async {
      final session = _Session();
      session.me = {
        'payment_methods': {'cash': cash, 'qris_dynamic': qr},
      };
      await tester.pumpWidget(
        MaterialApp(
          theme: appTheme(),
          home: Scaffold(
            body: Builder(
              builder: (context) => TextButton(onPressed: () => pickPayMethod(context, session, 20000), child: const Text('Pilih')),
            ),
          ),
        ),
      );
      await tester.tap(find.text('Pilih'));
      await tester.pumpAndSettle();
      expect(find.text('Terima tunai'), cash ? findsOneWidget : findsNothing);
      expect(find.text('Tampilkan QRIS'), qr ? findsOneWidget : findsNothing);
      expect(find.text('Split: tunai + QRIS'), cash && qr ? findsOneWidget : findsNothing);
    });
  }
}
