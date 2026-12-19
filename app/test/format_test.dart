import 'package:barrapos/core/format.dart';
import 'package:barrapos/screens/health_screen.dart';
import 'package:barrapos/screens/paid_screen.dart';
import 'package:barrapos/ui/widgets.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('rupiah', () {
    expect(rupiah(0), 'Rp 0');
    expect(rupiah(25000), 'Rp 25.000');
    expect(rupiah(1284000), 'Rp 1.284.000');
    expect(rupiah(-22000), '−Rp 22.000');
    expect(rupiah(950, symbol: false), '950');
  });

  test('amountInWords matches the spoken announcement', () {
    expect(amountInWords(25000), 'dua puluh lima ribu');
    expect(amountInWords(1000), 'seribu');
    expect(amountInWords(11000), 'sebelas ribu');
    expect(amountInWords(15500), 'lima belas ribu lima ratus');
    expect(amountInWords(100000), 'seratus ribu');
    expect(amountInWords(1250000), 'satu juta dua ratus lima puluh ribu');
    expect(amountInWords(10000000), 'sepuluh juta');
    expect(amountInWords(111111), 'seratus sebelas ribu seratus sebelas');
  });

  test('keypad', () {
    expect(applyKey(0, '2'), 2);
    expect(applyKey(25, '000'), 25000);
    expect(applyKey(25000, '<'), 2500);
    expect(applyKey(9999999, '9'), 9999999); // capped at 10 million
  });

  test('device checks flag what silences the phone', () {
    final good = {
      'volume_pct': 80,
      'dnd': false,
      'battery_opt_ignored': true,
      'notifications_enabled': true,
      'bluetooth_audio': false,
      'manufacturer': 'Google',
    };
    expect(healthIssues(good, 'connected'), isEmpty);
    final bad = {...good, 'volume_pct': 10, 'battery_opt_ignored': false};
    expect(healthIssues(bad, 'offline').map((c) => c.title), [
      'Terhubung ke server',
      'Volume media',
      'Optimasi baterai',
    ]);
    expect(healthChecks({...good, 'manufacturer': 'Xiaomi'}, 'connected').last.title, 'Autostart (Xiaomi)');
  });
}
