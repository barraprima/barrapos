import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'api.dart';
import 'cart.dart';
import 'native.dart';

/// unpaired: a new phone (welcome). signedOut: the phone is set up for an
/// outlet and shows "Siapa yang bertugas?"; it keeps announcing payments.
/// needPin: signed in with email and password but no PIN yet.
/// kitchen: the phone is a kitchen screen (device mode), no people sign in.
enum Stage { loading, unpaired, signedOut, needPin, noShift, ready, kitchen }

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

  /// Role at sign-in: owner, admin, area_manager, outlet_manager, cashier.
  String role = 'cashier';
  bool get canSetUp => role == 'owner' || role == 'admin';
  bool get manages => role != 'cashier';

  Map<String, dynamic>? shift;
  String connection = 'stopped'; // from the soundbox service
  bool speak = true;
  String voice = '';
  String speechStyle = 'normal';

  Future<void> setSpeechStyle(String id) async {
    await Native.setSpeechStyle(id);
    speechStyle = id;
    notifyListeners();
  }

  List<String> voices = [];

  Future<void> setVoice(String id) async {
    await Native.setVoice(id);
    voice = id;
    notifyListeners();
  }

  String chime = 'classic';
  final palette = ValueNotifier<String>('navy');

  Future<void> setPalette(String id) async {
    await _prefs?.setString('palette', id);
    palette.value = id;
  }

  Future<void> setChime(String id) async {
    await Native.setChime(id);
    chime = id;
    notifyListeners();
  }

  /// Intent shown on the QRIS screen; that screen handles its own payment.
  String? showingIntent;
  final api = Api();
  final _payments = StreamController<PaymentEvent>.broadcast();
  Stream<PaymentEvent> get payments => _payments.stream;
  SharedPreferences? _prefs;

  bool get cashEnabled => me['payment_methods']?['cash'] != false;
  bool get dynamicEnabled => me['payment_methods']?['qris_dynamic'] != false;
  bool get pro => me['pro'] == true;

  /// Print the receipt automatically once an order is paid.
  bool get autoPrint => _prefs?.getBool('auto_print') ?? false;
  Future<void> setAutoPrint(bool on) async {
    await _prefs?.setBool('auto_print', on);
    notifyListeners();
  }

  /// Pro checkout mode, remembered per phone: menu or amount (fast charge).
  String get checkoutMode => _prefs?.getString('checkout_mode') ?? 'menu';
  Future<void> setCheckoutMode(String m) async {
    await _prefs?.setString('checkout_mode', m);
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
    palette.value = _prefs!.getString('palette') ?? 'navy';
    Native.events().listen((e) {
      if (e['type'] == 'voices') {
        voices = List<String>.from(e['voices'] as List);
        notifyListeners();
      } else if (e['type'] == 'state') {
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
    voice = st['voice'] as String? ?? '';
    speechStyle = st['speechStyle'] as String? ?? 'normal';
    voices = List<String>.from(st['voices'] as List? ?? []);
    chime = st['chime'] as String? ?? 'classic';
    speak = st['speak'] as bool? ?? true;
    if (st['paired'] != true) return _go(Stage.unpaired);
    await Native.startService();
    final cached = _prefs!.getString('me');
    if (cached != null) me = jsonDecode(cached) as Map<String, dynamic>;
    staffId = _prefs!.getString('staff_id');
    staffName = _prefs!.getString('staff_name');
    role = _prefs!.getString('staff_role') ?? 'cashier';
    api.staffToken = _prefs!.getString('staff_token');
    await _guard(() async {
      me = await api.get('/me');
      await _prefs!.setString('me', jsonEncode(me));
    });
    if (stage == Stage.unpaired) return;
    if (isKitchen) return _go(Stage.kitchen);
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
    await Native.startService();
    await _signedIn(r);
    me = await api.get('/me');
    await _prefs!.setString('me', jsonEncode(me));
    if (r['has_pin'] != true) return _go(Stage.needPin);
    await refreshShift();
  }

  Future<void> _signedIn(Map<String, dynamic> r) async {
    staffId = '${r['member_id']}';
    staffName = '${r['name']}';
    role = '${r['role'] ?? 'cashier'}';
    api.staffToken = '${r['staff_token']}';
    await _prefs!.setString('staff_id', staffId!);
    await _prefs!.setString('staff_name', staffName!);
    await _prefs!.setString('staff_role', role);
    await _prefs!.setString('staff_token', api.staffToken!);
  }

  /// Owner first run: account, business, first outlet, optional Pro trial,
  /// then this phone signs in at that outlet. Returns the portal token, used
  /// right after for "Tambah kasir".
  Future<String> signUpOwner({
    required String name,
    required String email,
    required String password,
    required String business,
    required String outlet,
    required bool tryPro,
  }) async {
    final s = await Portal.signUp(name: name, email: email, password: password);
    final token = '${s['token']}';
    final p = Portal(token);
    final biz = await p.post('/v1/portal/businesses', {'name': business});
    final base = '/v1/portal/businesses/${biz['id']}';
    final out = await p.post('$base/outlets', {'name': outlet});
    if (tryPro) await p.post('$base/outlets/${out['id']}/pro-trial');
    await login(email, password, outletId: '${out['id']}', deviceName: 'HP kasir $outlet');
    ownerSetup = (portal: p, base: base, outletId: '${out['id']}');
    return token;
  }

  /// Portal access right after the owner's sign-up (Tambah kasir).
  ({Portal portal, String base, String outletId})? ownerSetup;

  /// People who may work at this outlet ("Siapa yang bertugas?").
  Future<List<Map<String, dynamic>>> people() async {
    final r = await api.get('/people');
    final list = (r['people'] as List? ?? []).cast<Map<String, dynamic>>();
    await _prefs!.setString('people', jsonEncode(list));
    return list;
  }

  /// The last list, for showing names while offline.
  List<Map<String, dynamic>> get cachedPeople {
    final c = _prefs?.getString('people');
    return c == null ? [] : (jsonDecode(c) as List).cast<Map<String, dynamic>>();
  }

  /// Switch person with a PIN. The shift on this phone stays open.
  Future<void> pinLogin(String userId, String pin) async {
    final r = await api.post('/pin-login', {'user_id': userId, 'pin': pin});
    await _signedIn(r);
    await refreshShift();
  }

  /// "Buat PIN" after an email login.
  Future<void> setPin(String pin) async {
    await call(() => api.put('/me/pin', {'pin': pin}));
    if (stage == Stage.needPin) await refreshShift();
  }

  /// Sets the PIN without leaving the PIN screen (owner first run).
  Future<void> setPinOnly(String pin) => call(() => api.put('/me/pin', {'pin': pin}));

  /// Ganti kasir: end this person's session, back to the name list.
  Future<void> switchPerson() async {
    try {
      await api.post('/staff/sign-out');
    } on ApiError catch (_) {}
    await _clearStaff();
    _go(Stage.signedOut);
  }

  /// Pairing with a code from the portal (kitchen screens, owner phones).
  bool get isKitchen => me['mode'] == 'kitchen';

  Future<void> pair(String code, String deviceName) async {
    final p = await Api.pair(code.trim().toUpperCase(), deviceName, installId);
    await Native.setCredentials(apiBase, '${p['device_id']}', '${p['refresh_token']}');
    me = await api.get('/me');
    await _prefs!.setString('me', jsonEncode(me));
    _go(isKitchen ? Stage.kitchen : Stage.signedOut);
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

  Future<Map<String, dynamic>> closeShift(int counted, String reason, {bool force = false}) async {
    final s = await call(
      () => api.post('/shifts/close', {'counted_cash': counted, 'variance_reason': reason, 'force': force}),
    );
    shift = null;
    _go(Stage.noShift);
    return s;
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
    if (e.code == 'payment_disabled') await refreshMe();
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
    role = 'cashier';
    for (final k in ['staff_id', 'staff_name', 'staff_role', 'staff_token']) {
      await _prefs?.remove(k);
    }
  }

  void _go(Stage s) {
    stage = s;
    notifyListeners();
  }
}
