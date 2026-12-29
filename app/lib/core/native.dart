import 'package:flutter/services.dart';

/// Bridge to the Kotlin side, which owns the device tokens, the
/// foreground soundbox service and the device checks.
class Native {
  static const _m = MethodChannel('barrapos/native');
  static const _e = EventChannel('barrapos/events');

  static Stream<Map<String, dynamic>> events() =>
      _e.receiveBroadcastStream().map((e) => Map<String, dynamic>.from(e as Map));

  static Future<Map<String, dynamic>> status() async =>
      Map<String, dynamic>.from(await _m.invokeMethod('status') as Map);

  static Future<void> setCredentials(String apiBase, String deviceId, String refreshToken) =>
      _m.invokeMethod('setCredentials', {'api_base': apiBase, 'device_id': deviceId, 'refresh_token': refreshToken});

  /// Throws [PlatformException] with code `revoked` or `offline`.
  static Future<String> accessToken() async => await _m.invokeMethod('accessToken') as String;

  static Future<void> startService() => _m.invokeMethod('startService');
  static Future<void> unpair() => _m.invokeMethod('unpair');
  static Future<void> setSpeechStyle(String id) => _m.invokeMethod('setSpeechStyle', {'style': id});
  static Future<void> setVoice(String id) => _m.invokeMethod('setVoice', {'voice': id});
  static Future<void> previewVoice() => _m.invokeMethod('previewVoice');
  static Future<void> setChime(String id) => _m.invokeMethod('setChime', {'chime': id});
  static Future<void> previewChime(String id) => _m.invokeMethod('previewChime', {'chime': id});
  static Future<void> setSpeak(bool on) => _m.invokeMethod('setSpeak', {'on': on});
  static Future<void> testSound(int amount) => _m.invokeMethod('testSound', {'amount': amount});
  static Future<Map<String, dynamic>> health() async =>
      Map<String, dynamic>.from(await _m.invokeMethod('health') as Map);
  static Future<void> open(String what) => _m.invokeMethod(what);
  static Future<void> openUrl(String url) => _m.invokeMethod('openUrl', {'url': url});

  /// Prints text lines on the paired Bluetooth printer (ESC/POS).
  static Future<void> printReceipt(List<String> lines) => _m.invokeMethod('printLines', {'lines': lines});
  static Future<int> printerWidth() async => (await _m.invokeMethod('printerWidth') as int?) ?? 32;
  static Future<List<Map<String, dynamic>>> bondedPrinters() async =>
      ((await _m.invokeMethod('bondedPrinters') as List?) ?? [])
          .map((e) => Map<String, dynamic>.from(e as Map))
          .toList();
  static Future<void> setPrinter(String address, String name, int width) =>
      _m.invokeMethod('setPrinter', {'address': address, 'name': name, 'width': width});
  static Future<Map<String, dynamic>> printerStatus() async =>
      Map<String, dynamic>.from(await _m.invokeMethod('printerStatus') as Map);
}
