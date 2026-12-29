import 'package:barrapos/core/api.dart';
import 'package:barrapos/core/cart.dart';
import 'package:barrapos/screens/pro/option_sheet.dart';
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
        {
          'name': 'Latte',
          'id': 'latte',
          'sellable': 2,
          'option_groups': [
            {
              'name': 'Ukuran',
              'min_select': 1,
              'max_select': 1,
              'options': [
                {'id': 'large', 'name': 'Besar'},
              ],
            },
          ],
        },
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
  testWidgets('Sold out sizes are skipped and combinations respect remaining stock', (tester) async {
    final item = <String, dynamic>{
      'id': 'latte',
      'name': 'Latte',
      'price': 18000,
      'choice_limits': {'large': 0, 'regular': 2, 'extra,regular': 0},
      'option_groups': [
        {
          'id': 'size',
          'name': 'Ukuran',
          'min_select': 1,
          'max_select': 1,
          'options': [
            {'id': 'large', 'name': 'Large', 'sellable': 0, 'price_delta': 0},
            {'id': 'regular', 'name': 'Regular', 'sellable': 2, 'price_delta': 0},
          ],
        },
        {
          'id': 'toppings',
          'name': 'Topping',
          'min_select': 0,
          'max_select': 1,
          'options': [
            {'id': 'extra', 'name': 'Extra', 'price_delta': 0},
          ],
        },
      ],
    };
    final cart = Cart();
    await tester.pumpWidget(
      MaterialApp(
        theme: appTheme(),
        home: Scaffold(
          body: Builder(
            builder: (context) => TextButton(
              onPressed: () async {
                final line = await showOptionSheet(context, item, cart: cart);
                if (line != null) cart.add(line);
              },
              child: const Text('Pilih'),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('Pilih'));
    await tester.pumpAndSettle();
    expect(tester.widget<FilterChip>(find.widgetWithText(FilterChip, 'Large · Habis')).onSelected, isNull);
    expect(tester.widget<FilterChip>(find.widgetWithText(FilterChip, 'Regular · Sisa 2')).selected, isTrue);
    await tester.tap(find.text('Extra'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Kombinasi ini habis'), findsOneWidget);
    await tester.tap(find.text('Extra'));
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('Tambah ·'));
    await tester.pumpAndSettle();
    expect(cart.optionQty('regular'), 1);
    expect(Cart.remainingCombination(item, cart.lines.first.options, cart), 1);
  });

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

    await tap('Latte · Ukuran · Besar');
    await tester.enterText(find.byType(TextField).first, '5');
    await tester.enterText(find.widgetWithText(TextFormField, 'SKU pilihan (opsional)'), 'LAT-L');
    await tap('Simpan stok');
    expect(manager.fake.route, '/manage/inventory/a/large');
    expect((manager.fake.payload as Map)['sku'], 'LAT-L');
    await tap('Resep');
    await tap('Latte · Ukuran · Besar');
    await tester.enterText(find.byType(TextFormField), '250');
    await tap('Simpan resep');
    expect(manager.fake.route, '/manage/inventory/a/large/recipe');
    expect(manager.fake.payload, {
      'revision': 0,
      'mode': 'replace',
      'parts': {'ing': 250},
    });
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
