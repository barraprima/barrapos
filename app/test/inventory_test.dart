import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/pro/inventory_screen.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _Api extends Api {
  String? route;
  Object? payload;
  @override
  Future<Map<String, dynamic>> get(String path) async {
    if (path.endsWith('/ing')) return {'movements': []};
    return {
      'items': [
        {'name': 'Latte', 'id': 'latte', 'sellable': 2},
      ],
      'ingredients': [
        {
          'name': 'Susu',
          'id': 'ing',
          'unit': 'ml',
          'stock': {'minimum': 400, 'quantity': 300, 'revision': 4},
        },
      ],
      'recipes': {
        'latte': {
          'parts': {'ing': 150},
          'revision': 2,
        },
      },
    };
  }

  @override
  Future<Map<String, dynamic>> post(String path, [Object? body]) async {
    route = path;
    payload = body;
    return {};
  }
}

class _Manager extends Session {
  final fake = _Api();
  @override
  Api get api => fake;
  @override
  Future<Never?> loadMenu() async => null;
}

void main() {
  testWidgets('Manager edits per-serving recipe and receives ingredient stock', (tester) async {
    final manager = _Manager()..me = {'outlet_id': 'a', 'outlet_name': 'Tebet'};
    await tester.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: InventoryScreen(session: manager),
      ),
    );
    await tester.pumpAndSettle();
    Future<void> tap(String text) async {
      final target = find.text(text);
      await tester.ensureVisible(target);
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    await tap('Resep');
    await tap('Latte');
    expect(find.text('150'), findsOneWidget);
    await tester.enterText(find.byType(TextFormField), '200');
    await tap('Simpan resep');
    expect(manager.fake.route, '/manage/inventory/a/latte/recipe');
    expect(manager.fake.payload, {
      'revision': 2,
      'parts': {'ing': 200},
    });
    await tap('Bahan');
    await tap('Susu');
    await tester.enterText(find.byType(TextField).first, '100');
    await tap('Simpan stok');
    expect(manager.fake.route, '/manage/inventory/a/ing');
    expect(manager.fake.payload, {'kind': 'in', 'revision': 4, 'quantity': 100, 'minimum': 400, 'note': ''});
  });
}
