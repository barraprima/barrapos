import 'package:flutter/services.dart';

/// Bridge to the Kotlin side, which owns the device tokens, the
/// foreground soundbox service and the device checks.
class Native {
  static const _m = MethodChannel('barrapos/native');
  static const _e = EventChannel('barrapos/events');

  static Stream<Map<String, dynamic>> events() => _e
      .receiveBroadcastStream()
      .map((e) => Map<String, dynamic>.from(e as Map));

  static Future<Map<String, dynamic>> status() async =>
      Map<String, dynamic>.from(await _m.invokeMethod('status') as Map);

  static Future<void> setCredentials(String apiBase, String deviceId, String refreshToken) =>
      _m.invokeMethod('setCredentials', {
        'api_base': apiBase,
        'device_id': deviceId,
        'refresh_token': refreshToken,
      });

  /// Throws [PlatformException] with code `revoked` or `offline`.
  static Future<String> accessToken() async => await _m.invokeMethod('accessToken') as String;

  static Future<void> startService() => _m.invokeMethod('startService');
  static Future<void> unpair() => _m.invokeMethod('unpair');
  static Future<void> setSpeak(bool on) => _m.invokeMethod('setSpeak', {'on': on});
  static Future<void> testSound(int amount) => _m.invokeMethod('testSound', {'amount': amount});
  static Future<Map<String, dynamic>> health() async =>
      Map<String, dynamic>.from(await _m.invokeMethod('health') as Map);
  static Future<void> open(String what) => _m.invokeMethod(what);
}
