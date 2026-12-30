import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/entry/welcome_screen.dart';
import 'package:barrapos/screens/entry/who_screen.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _Session extends Session {
  String? paired, selected, person;
  @override
  Future<void> pair(String code, String deviceName) async {
    paired = code;
  }

  @override
  Future<void> login(String email, String password, {String? outletId, String deviceName = ''}) async {
    if (outletId == null) {
      throw ApiError(409, 'choose_outlet', 'choose', '', {
        'outlets': List.generate(21, (i) => {'id': 'o$i', 'name': 'Outlet $i'}),
      });
    }
    selected = outletId;
  }

  @override
  Future<List<Map<String, dynamic>>> people() async =>
      List.generate(8, (i) => {'name': 'Petugas $i', 'user_id': 'p$i', 'role': 'cashier', 'has_pin': i > 0});
  @override
  Future<void> pinLogin(String userId, String pin) async {
    person = userId;
  }
}

void main() {
  Future<void> tap(WidgetTester t, String text) async {
    final target = find.text(text).first;
    await t.ensureVisible(target);
    await t.pumpAndSettle();
    await t.tap(target);
    await t.pumpAndSettle();
  }

  Future<void> form(WidgetTester t) async {
    await t.enterText(find.byType(TextField).first, 'staff@example.test');
    await t.enterText(find.byType(TextField).last, 'test-password');
    await tap(t, 'Masuk ke kasir');
  }

  testWidgets('New phone offers distinct owner and register paths and accepts a cashier code', (t) async {
    t.view.physicalSize = const Size(360, 720);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final s = _Session();
    await t.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: WelcomeScreen(session: s),
      ),
    );
    expect(find.text('Daftar usaha baru'), findsOneWidget);
    await tap(t, 'Kelola usaha');
    expect(find.text('Masuk pemilik'), findsOneWidget);
    expect(find.textContaining('null'), findsNothing);
    await t.pageBack();
    await t.pumpAndSettle();
    await tap(t, 'Buka kasir');
    await tap(t, 'Pakai kode dari pemilik');
    await t.enterText(find.byType(TextField).first, 'abcd-2345');
    await tap(t, 'Pasangkan');
    expect(s.paired, 'ABCD2345');
    expect(find.byType(WelcomeScreen), findsOneWidget);
    expect(s.selected, isNull);
  });
  testWidgets('Email login searches all assigned outlets on a tablet', (t) async {
    final s = _Session();
    await t.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: WelcomeScreen(session: s),
      ),
    );
    await tap(t, 'Buka kasir');
    await form(t);
    await t.enterText(find.byType(TextField).last, '20');
    await t.pumpAndSettle();
    await tap(t, 'Outlet 20');
    expect(s.selected, 'o20');
  });
  testWidgets('Returning staff can search and enter PIN, email fallback stays at this outlet', (t) async {
    final s = _Session()
      ..me = {'business_id': 'biz', 'business_name': 'Kopi', 'outlet_name': 'Tebet', 'outlet_id': 'o7'}
      ..stage = Stage.signedOut;
    await t.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: WhoScreen(session: s),
      ),
    );
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextField), '7');
    await t.pumpAndSettle();
    await tap(t, 'Petugas 7');
    for (final n in ['1', '2', '3', '4']) {
      await tap(t, n);
    }
    await tap(t, 'Masuk');
    expect(s.person, 'p7');
    await tap(t, 'Masuk via email');
    await form(t);
    expect(s.selected, 'o7');
  });
}
