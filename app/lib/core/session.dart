import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'cart.dart';
import 'native.dart';

/// unpaired and signedOut both show the login screen; signedOut means the
/// phone is still set up for an outlet and keeps announcing payments.
enum Stage { loading, unpaired, signedOut, noShift, ready }

/// A payment the soundbox service just announced.
class PaymentEvent {
  PaymentEvent(Map<String, dynamic> m)
    : paymentId = '${m['payment_id'] ?? ''}',
      amount = (m['amount'] as num? ?? 0).toInt(),
      method = '${m['method'] ?? ''}',
      issuer = '${m['issuer'] ?? ''}',
      intentId = '${m['intent_id'] ?? ''}',
      paidAt = DateTime.tryParse('${m['paid_at']}') ?? DateTime.now();
  final String paymentId, method, issuer, intentId;
  final int amount;
  final DateTime paidAt;
}

/// App state: pairing, the signed-in cashier and the open shift.
class Session extends ChangeNotifier {
  Stage stage = Stage.loading;
  Map<String, dynamic> me = {};
  String? staffId, staffName;
  Map<String, dynamic>? shift;
  String connection = 'stopped'; // from the soundbox service
  bool speak = true;

  /// Intent shown on the QRIS screen; that screen handles its own payment.
  String? showingIntent;
  final api = Api();
  final _payments = StreamController<PaymentEvent>.broadcast();
  Stream<PaymentEvent> get payments => _payments.stream;
  SharedPreferences? _prefs;

  bool get pro => me['pro'] == true;

  /// Print the receipt automatically once an order is paid.
  bool get autoPrint => _prefs?.getBool('auto_print') ?? false;
  Future<void> setAutoPrint(bool on) async {
    await _prefs?.setBool('auto_print', on);
    notifyListeners();
  }

  int get serviceBp => (me['service_rate_bp'] as num? ?? 0).toInt();
  int get pb1Bp => (me['pb1_rate_bp'] as num? ?? 0).toInt();

  MenuData? menu;
  final cart = Cart();

  /// Loads the menu; the server answers 304 when nothing changed.
  Future<MenuData?> loadMenu() async {
    try {
      final m = await api.get('/menu');
      menu = MenuData(m);
      notifyListeners();
    } on ApiError catch (_) {
      // Keep the cached menu when offline.
    }
    return menu;
  }

  /// Refreshes outlet details (Pro, tax rates) from /me.
  Future<void> refreshMe() async {
    try {
      me = await api.get('/me');
      await _prefs!.setString('me', jsonEncode(me));
      notifyListeners();
    } on ApiError catch (_) {}
  }

  String get outletLabel {
    final b = '${me['business_name'] ?? ''}', o = '${me['outlet_name'] ?? ''}';
    return [b, o].where((s) => s.isNotEmpty).join(' · ');
  }

  Future<void> init() async {
    _prefs = await SharedPreferences.getInstance();
    Native.events().listen((e) {
      if (e['type'] == 'state') {
        connection = '${e['state']}';
        if (connection == 'revoked') {
          unpair();
        } else {
          notifyListeners();
        }
      } else if (e['type'] == 'payment') {
        _payments.add(PaymentEvent(e));
      }
    });
    final st = await Native.status();
    speak = st['speak'] as bool? ?? true;
    if (st['paired'] != true) return _go(Stage.unpaired);
    await Native.startService();
    final cached = _prefs!.getString('me');
    if (cached != null) me = jsonDecode(cached) as Map<String, dynamic>;
    staffId = _prefs!.getString('staff_id');
    staffName = _prefs!.getString('staff_name');
    api.staffToken = _prefs!.getString('staff_token');
    await _guard(() async {
      me = await api.get('/me');
      await _prefs!.setString('me', jsonEncode(me));
    });
    if (stage == Stage.unpaired) return;
    await afterSignIn();
  }

  /// A random id for this app installation, kept across logins and
  /// unpairing, so the server reuses this phone's device record.
  String get installId {
    var id = _prefs!.getString(_installKey);
    if (id == null) {
      final r = Random.secure();
      id = List.generate(16, (_) => r.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
      _prefs!.setString(_installKey, id);
    }
    return id;
  }

  static const _installKey = 'install_id';

  /// Cashier login with the email and password set by the owner. Throws
  /// [ApiError] `choose_outlet` (with `details['outlets']`) when the
  /// cashier works at several outlets; call again with [outletId].
  Future<void> login(String email, String password, {String? outletId, String deviceName = ''}) async {
    final r = await Api.public('/login', {
      'email': email.trim(),
      'password': password,
      'install_id': installId,
      'device_name': deviceName.isEmpty ? '${me['device_name'] ?? 'HP kasir'}' : deviceName,
      'outlet_id': ?outletId,
    });
    await Native.setCredentials(apiBase, '${r['device_id']}', '${r['refresh_token']}');
    staffId = '${r['member_id']}';
    staffName = '${r['name']}';
    api.staffToken = '${r['staff_token']}';
    await _prefs!.setString('staff_id', staffId!);
    await _prefs!.setString('staff_name', staffName!);
    await _prefs!.setString('staff_token', api.staffToken!);
    me = await api.get('/me');
    await _prefs!.setString('me', jsonEncode(me));
    await refreshShift();
  }

  /// Pairing with a code from the portal (kitchen screens, owner phones).
  Future<void> pair(String code, String deviceName) async {
    final p = await Api.pair(code.trim().toUpperCase(), deviceName, installId);
    await Native.setCredentials(apiBase, '${p['device_id']}', '${p['refresh_token']}');
    me = await api.get('/me');
    await _prefs!.setString('me', jsonEncode(me));
    _go(Stage.signedOut);
  }

  Future<List<Map<String, dynamic>>> roster() async {
    final r = await api.get('/staff');
    return (r['staff'] as List? ?? []).cast<Map<String, dynamic>>();
  }

  Future<void> signIn(String memberId, String pin) async {
    final r = await api.post('/staff/sign-in', {'member_id': memberId, 'pin': pin});
    staffId = '${r['member_id']}';
    staffName = '${r['name']}';
    api.staffToken = '${r['staff_token']}';
    await _prefs!.setString('staff_id', staffId!);
    await _prefs!.setString('staff_name', staffName!);
    await _prefs!.setString('staff_token', api.staffToken!);
    await afterSignIn();
  }

  Future<void> afterSignIn() async {
    if (api.staffToken == null) return _go(Stage.signedOut);
    await refreshShift();
  }

  Future<void> refreshShift() async {
    try {
      shift = await api.get('/shifts/current');
      _go(Stage.ready);
    } on ApiError catch (e) {
      if (e.code == 'no_open_shift' || e.status == 404 || e.status == 409) {
        shift = null;
        _go(Stage.noShift);
      } else if (!await _handle(e)) {
        // Offline: keep the cashier working with what we know.
        _go(shift == null ? Stage.noShift : Stage.ready);
      }
    }
  }

  Future<void> openShift(int openingCash) async {
    shift = await call(() => api.post('/shifts/open', {'opening_cash': openingCash}));
    _go(Stage.ready);
  }

  Future<Map<String, dynamic>> closeShift(int counted, String reason) async {
    final s = await call(() => api.post('/shifts/close', {'counted_cash': counted, 'variance_reason': reason}));
    shift = null;
    _go(Stage.noShift);
    return s;
  }

  Future<void> signOut() async {
    try {
      await api.post('/staff/sign-out');
    } on ApiError catch (_) {}
    await _clearStaff();
    _go(Stage.signedOut);
  }

  Future<void> unpair() async {
    await Native.unpair();
    final install = _prefs?.getString(_installKey);
    final auto = _prefs?.getBool('auto_print');
    await _prefs?.clear();
    if (install != null) await _prefs?.setString(_installKey, install);
    if (auto != null) await _prefs?.setBool('auto_print', auto);
    me = {};
    shift = null;
    await _clearStaff();
    _go(Stage.unpaired);
  }

  Future<void> setSpeak(bool on) async {
    speak = on;
    await Native.setSpeak(on);
    notifyListeners();
  }

  /// Runs an API call; a revoked device or ended cashier session moves the
  /// app back to pairing or PIN entry before the error reaches the screen.
  Future<T> call<T>(Future<T> Function() f) async {
    try {
      return await f();
    } on ApiError catch (e) {
      await _handle(e);
      rethrow;
    }
  }

  Future<void> _guard(Future<void> Function() f) async {
    try {
      await f();
    } on ApiError catch (e) {
      await _handle(e);
    }
  }

  Future<bool> _handle(ApiError e) async {
    // Only the native token refresh can say the device is revoked; a
    // stray 401 must never unpair the counter phone.
    if (e.code == 'device_revoked') {
      await unpair();
      return true;
    }
    if (e.code == 'cashier_required') {
      await _clearStaff();
      _go(Stage.signedOut);
      return true;
    }
    return false;
  }

  Future<void> _clearStaff() async {
    staffId = staffName = api.staffToken = null;
    for (final k in ['staff_id', 'staff_name', 'staff_token']) {
      await _prefs?.remove(k);
    }
  }

  void _go(Stage s) {
    stage = s;
    notifyListeners();
  }
}
