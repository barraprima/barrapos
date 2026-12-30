import 'dart:convert';

import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/owner_tools.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class _Device extends Session {
  int refreshes = 0;
  @override
  Future<List<Map<String, dynamic>>> people() async {
    refreshes++;
    return [];
  }
}

class _Portal extends Portal {
  _Portal() : super('test');
  final outlets = <Map<String, dynamic>>[
    {'id': 'a', 'name': 'Tebet'},
  ];
  final members = <Map<String, dynamic>>[];
  Map<String, dynamic>? patchBody;
  @override
  Future<Map<String, dynamic>> get(String path) async {
    if (path.endsWith('/members')) return {'members': members};
    if (path.endsWith('/outlets')) return {'outlets': outlets};
    throw StateError(path);
  }

  @override
  Future<Map<String, dynamic>> post(String path, [Object? body]) async {
    final input = body as Map<String, dynamic>;
    if (path.endsWith('/pairing-codes')) {
      expect(path, '/v1/portal/businesses/biz/outlets/a/pairing-codes');
      expect(input, {'mode': 'cashier'});
      return {'code': 'ABCD2345', 'expires_at': '2030-02-01T11:00:00Z'};
    }
    if (path.endsWith('/outlets')) {
      outlets.add({...input, 'id': 'b'});
      return outlets.last;
    }
    if (path.endsWith('/members')) {
      members.add({...input, 'id': 'c', 'scope_outlet_ids': input['outlet_ids'], 'has_pin': true});
      return members.last;
    }
    throw StateError(path);
  }

  @override
  Future<Map<String, dynamic>> patch(String path, Object body) async {
    expect(path, '/v1/portal/businesses/biz/members/c');
    patchBody = body as Map<String, dynamic>;
    return {};
  }
}

void main() {
  test('Account verification keeps the device business and excludes cashier memberships', () async {
    final paths = <String>[];
    await http.runWithClient(
      () async {
        final portal = await Portal.login('owner@example.test', 'example-password');
        final businesses = await ownerBusinesses(portal, 'biz');
        expect(businesses.single['name'], 'Kopi');
        expect(await ownerBusinesses(portal, 'cashier'), isEmpty);
        await portal.patch('/v1/portal/businesses/biz/members/c', {'pin': '3456'});
        await portal.logout();
      },
      () => MockClient((req) async {
        paths.add('${req.method} ${req.url.path}');
        if (req.url.path == '/v1/auth/login') return http.Response('{"token":"temporary"}', 200);
        expect(req.headers['authorization'], 'Bearer temporary');
        if (req.url.path == '/v1/portal/me') {
          return http.Response(
            jsonEncode({
              'memberships': [
                {'business_id': 'biz', 'role': 'owner'},
                {'business_id': 'other', 'role': 'admin'},
                {'business_id': 'cashier', 'role': 'cashier'},
              ],
            }),
            200,
          );
        }
        if (req.url.path.endsWith('/biz')) return http.Response('{"business":{"id":"biz","name":"Kopi"}}', 200);
        return http.Response('', 204);
      }),
    );
    expect(paths, contains('PATCH /v1/portal/businesses/biz/members/c'));
    expect(paths.last, 'POST /v1/auth/logout');
  });
  testWidgets('Create outlet, assign cashier to two outlets, reset PIN without changing device', (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final portal = _Portal();
    final s = _Device()
      ..me = {'business_id': 'biz', 'outlet_id': 'a'}
      ..role = 'owner';
    await tester.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: OwnerTools(
          session: s,
          portal: portal,
          businesses: const [
            {'id': 'biz', 'name': 'Kopi'},
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();
    Future<void> tap(String text) async {
      final f = find.text(text).first;
      await tester.ensureVisible(f);
      await tester.pumpAndSettle();
      await tester.tap(f);
      await tester.pumpAndSettle();
    }

    await tap('Kode HP kasir');
    expect(find.text('ABCD2345'), findsOneWidget);
    await tap('Tutup');
    await tap('Tambah outlet');
    await tester.enterText(find.byType(TextFormField).first, 'Bali');
    await tap('WITA');
    await tap('Simpan outlet');
    expect(portal.outlets.last['time_zone'], 'Asia/Makassar');
    await tap('Tambah kasir di sini');
    expect(tester.widget<CheckboxListTile>(find.byKey(const ValueKey('b'))).value, isTrue);
    await tester.enterText(find.byType(TextFormField).first, 'Rina');
    await tester.enterText(find.byKey(const ValueKey('pin')), '0234');
    await tap('Tebet');
    await tap('Simpan kasir');
    expect(portal.members.single['role'], 'cashier');
    expect(portal.members.single['pin'], '0234');
    expect(portal.members.single['outlet_ids'], unorderedEquals(['a', 'b']));
    await tap('Rina');
    await tester.enterText(find.byKey(const ValueKey('pin')), '123456');
    await tap('Simpan kasir');
    expect(portal.patchBody, {'pin': '123456'});
    expect(s.me['outlet_id'], 'a');
    expect(s.refreshes, 2);

    // Removing an assignment needs confirmation, and sends no PIN.
    await tap('Rina');
    await tap('Tebet');
    await tap('Simpan kasir');
    await tap('Batal');
    expect(portal.patchBody, {'pin': '123456'});
    await tap('Simpan kasir');
    await tap('Ubah akses');
    expect(portal.patchBody, {
      'outlet_ids': ['b'],
    });

    // Switching login method must not send a PIN to an existing email account.
    await tap('Tambah kasir');
    await tester.enterText(find.byType(TextFormField).first, 'Budi');
    await tester.enterText(find.byKey(const ValueKey('pin')), '4567');
    await tap('Masuk dengan email');
    await tester.enterText(find.byKey(const ValueKey('email')), 'budi@example.test');
    await tap('Simpan kasir');
    expect(portal.members.last, containsPair('email', 'budi@example.test'));
    expect(portal.members.last.containsKey('pin'), isFalse);
    expect(portal.members.last.containsKey('password'), isFalse);
    expect(portal.members.last['outlet_ids'], ['a']);
  });
}
