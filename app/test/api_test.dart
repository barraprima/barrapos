import 'package:barrapos/core/api.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;

void main() {
  test('API errors keep the server code and message', () {
    final r = http.Response('{"error":{"code":"invalid_pin","message":"wrong PIN"},"request_id":"req_1"}', 401);
    try {
      Api.decodeForTest(r);
      fail('expected ApiError');
    } on ApiError catch (e) {
      expect(e.status, 401);
      expect(e.code, 'invalid_pin');
      expect(e.message, 'wrong PIN');
      expect(e.requestId, 'req_1');
    }
  });
}
