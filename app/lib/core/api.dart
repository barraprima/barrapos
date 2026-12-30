import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

import 'native.dart';

const apiBase = String.fromEnvironment('API_BASE', defaultValue: 'https://api.barraprima.com');

class ApiError implements Exception {
  ApiError(this.status, this.code, this.message, [this.requestId = '', this.details = const {}]);
  final int status;
  final String code;
  final String message;
  final String requestId;

  /// The whole error object, e.g. `outlets` for `choose_outlet`.
  final Map details;

  bool get offline => status == 0;

  @override
  String toString() => '$code: $message';
}

/// Calls the BarraPOS API as this device. The access token comes from the
/// native side; the staff token (cashier PIN session) is added when set.
class Api {
  Api({this.staffToken});
  String? staffToken;

  Future<Map<String, dynamic>> get(String path) => _send('GET', path);
  Future<Map<String, dynamic>> post(String path, [Object? body]) => _send('POST', path, body);
  Future<Map<String, dynamic>> put(String path, [Object? body]) => _send('PUT', path, body);
  Future<Map<String, dynamic>> send(String method, String path, [Object? body]) => _send(method, path, body);

  /// Unauthenticated app calls: pairing with a code, cashier login.
  static Future<Map<String, dynamic>> pair(String code, String name, String installId) =>
      public('/pair', {'code': code, 'name': name, 'install_id': installId});

  static Future<Map<String, dynamic>> public(String path, Map<String, dynamic> body) async {
    try {
      final r = await http
          .post(
            Uri.parse('$apiBase/v1/app$path'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode(body),
          )
          .timeout(const Duration(seconds: 20));
      return _decode(r);
    } on ApiError {
      rethrow;
    } catch (_) {
      throw ApiError(0, 'offline', 'Tidak ada koneksi internet');
    }
  }

  Future<Map<String, dynamic>> _send(String method, String path, [Object? body]) async {
    String token;
    try {
      token = await Native.accessToken();
    } on PlatformException catch (e) {
      if (e.code == 'revoked') throw ApiError(401, 'device_revoked', 'Perangkat dicabut');
      throw ApiError(0, 'offline', 'Tidak ada koneksi internet');
    }
    final headers = {
      'Authorization': 'Bearer $token',
      'Content-Type': 'application/json',
      'X-Staff-Token': ?staffToken,
    };
    final uri = Uri.parse('$apiBase/v1/app$path');
    try {
      final req = http.Request(method, uri)..headers.addAll(headers);
      if (body != null) req.body = jsonEncode(body);
      final r = await http.Response.fromStream(await req.send().timeout(const Duration(seconds: 15)));
      return _decode(r);
    } on ApiError {
      rethrow;
    } catch (_) {
      throw ApiError(0, 'offline', 'Tidak ada koneksi internet');
    }
  }

  @visibleForTesting
  static Map<String, dynamic> decodeForTest(http.Response r) => _decode(r);

  static Map<String, dynamic> _decode(http.Response r) {
    Object? body;
    try {
      body = r.body.isEmpty ? <String, dynamic>{} : jsonDecode(r.body);
    } on FormatException {
      body = <String, dynamic>{}; // e.g. an HTML page from the proxy
    }
    if (r.statusCode >= 200 && r.statusCode < 300) {
      return body is Map<String, dynamic> ? body : {'items': body};
    }
    // Errors are {"error": {"code", "message"}, "request_id"}.
    final m = body is Map && body['error'] is Map ? body['error'] as Map : (body is Map ? body : {});
    throw ApiError(
      r.statusCode,
      '${m['code'] ?? 'error'}',
      '${m['message'] ?? 'HTTP ${r.statusCode}'}',
      '${(body is Map ? body['request_id'] : null) ?? r.headers['x-request-id'] ?? ''}',
      m,
    );
  }
}

/// Short-lived account access for owner setup, separate from the POS session.
class Portal {
  Portal(this.token);
  final String token;

  static Future<Map<String, dynamic>> signUp({required String name, required String email, required String password}) =>
      _request('POST', '/v1/auth/signup', {'name': name, 'email': email.trim(), 'password': password}, null);

  Future<Map<String, dynamic>> post(String path, [Object? body]) => _request('POST', path, body, token);

  static Future<Portal> login(String email, String password) async {
    final result = await _request('POST', '/v1/auth/login', {'email': email.trim(), 'password': password}, null);
    return Portal(result['token'] as String);
  }

  Future<Map<String, dynamic>> get(String path) => _request('GET', path, null, token);
  Future<Map<String, dynamic>> patch(String path, Object body) => _request('PATCH', path, body, token);
  Future<void> logout() async {
    try {
      await post('/v1/auth/logout');
    } on ApiError {
      // Never persist or reuse the setup token.
    }
  }

  static Future<Map<String, dynamic>> _request(String method, String path, Object? body, String? token) async {
    try {
      final uri = Uri.parse('$apiBase$path');
      final headers = {'Content-Type': 'application/json', if (token != null) 'Authorization': 'Bearer $token'};
      final json = body == null ? null : jsonEncode(body);
      final request = switch (method) {
        'GET' => http.get(uri, headers: headers),
        'PATCH' => http.patch(uri, headers: headers, body: json),
        _ => http.post(uri, headers: headers, body: json),
      };
      final r = await request.timeout(const Duration(seconds: 20));
      return Api._decode(r);
    } on ApiError {
      rethrow;
    } catch (_) {
      throw ApiError(0, 'offline', 'Tidak ada koneksi internet');
    }
  }
}
