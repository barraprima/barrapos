import 'package:barrapos/core/session.dart';
import 'package:barrapos/screens/device_style_screen.dart';
import 'package:barrapos/screens/home_tab.dart';
import 'package:barrapos/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  test('Navy & Coral is the default and fallback', () {
    expect(Session().palette.value, 'navy');
    expect(appTheme().extension<Palette>(), Palette.navy);
    expect(appTheme('unknown').scaffoldBackgroundColor, Palette.navy.paper);
  });

  testWidgets('sales summary keeps the period and long totals on narrow screens', (tester) async {
    for (final palette in Palette.values) {
      await tester.pumpWidget(
        MaterialApp(
          theme: appTheme(palette.name),
          home: const Scaffold(
            body: SizedBox(
              width: 260,
              child: SalesSummary(outlet: false, total: 12345678901, count: 38, opened: '12.54'),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('12.54'), findsOneWidget);
      expect(find.textContaining('12.345.678.901', findRichText: true), findsOneWidget);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('preview is independent of tone, voice and saved theme', (tester) async {
    SharedPreferences.setMockInitialValues({'palette': 'iris'});
    final calls = <MethodCall>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(const MethodChannel('barrapos/events'), (_) async => null);
    messenger.setMockMethodCallHandler(const MethodChannel('barrapos/native'), (call) async {
      calls.add(call);
      if (call.method == 'status') {
        return {
          'chime': 'short',
          'speak': false,
          'voices': ['id-ID-local'],
        };
      }
      return null;
    });
    final session = Session();
    await session.init();
    expect(session.palette.value, 'iris');
    expect(session.chime, 'short');
    await tester.pumpWidget(
      ValueListenableBuilder<String>(
        valueListenable: session.palette,
        builder: (_, id, _) => MaterialApp(
          theme: appTheme(id),
          home: DeviceStyleScreen(session: session),
        ),
      ),
    );
    await tester.tap(find.byTooltip('Dengarkan Bip ganda'));
    await tester.pump();
    expect(calls.last.method, 'previewChime');
    expect(calls.last.arguments['chime'], 'double');
    expect(session.chime, 'short');
    await tester.tap(find.text('Klasik'));
    await tester.pumpAndSettle();
    expect(session.chime, 'classic');
    expect(calls.last.method, 'setChime');
    expect(session.speak, isFalse);
    await tester.tap(find.text('Ucapkan nominal'));
    await tester.pumpAndSettle();
    expect(calls.last.method, 'setSpeak');
    expect(session.speak, isTrue);
    await tester.tap(find.text('Tenang'));
    await tester.pumpAndSettle();
    expect(calls.last.method, 'setSpeechStyle');
    expect(calls.last.arguments['style'], 'calm');
    await tester.tap(find.text('Suara 1'));
    await tester.pumpAndSettle();
    expect(calls.last.method, 'setVoice');
    expect(session.voice, 'id-ID-local');
    expect(session.speechStyle, 'calm');
    await tester.tap(find.text('Pak Bos'));
    await tester.pumpAndSettle();
    expect(session.voice, 'id-ID-local');
    expect(session.speechStyle, 'boss');
    for (final label in ['Pak Bos', 'Suara 1']) {
      expect(tester.widget<ChoiceChip>(find.widgetWithText(ChoiceChip, label)).selected, isTrue);
    }
    await tester.ensureVisible(find.text('Dengarkan contoh Rp25.000'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Dengarkan contoh Rp25.000'));
    await tester.pump();
    expect(calls.last.method, 'previewVoice');
    await tester.scrollUntilVisible(find.text('Midnight'), 200);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Midnight'));
    await tester.pumpAndSettle();
    final dark = Theme.of(tester.element(find.text('Midnight')));
    expect(dark.brightness, Brightness.dark);
    expect(dark.scaffoldBackgroundColor, Palette.midnight.paper);
    expect(dark.colorScheme.surface, Palette.midnight.surface);
    await tester.ensureVisible(find.text('Biru laut'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Biru laut'));
    await tester.pumpAndSettle();
    expect((await SharedPreferences.getInstance()).getString('palette'), 'ocean');
    expect(tester.element(find.text('Biru laut')).accent, Palette.ocean.main);
    expect(session.chime, 'classic');
  });
}
