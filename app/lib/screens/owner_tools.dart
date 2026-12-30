import 'package:flutter/foundation.dart' show setEquals;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/api.dart';
import '../core/format.dart';
import '../core/session.dart';
import '../ui/theme.dart';
import '../ui/widgets.dart';

typedef _Row = Map<String, dynamic>;
const _zones = {'Asia/Jakarta': 'WIB', 'Asia/Makassar': 'WITA', 'Asia/Jayapura': 'WIT'};

/// A paired phone is limited to its own business. New phones can select
/// among the businesses the account owns or administers.
Future<List<Map<String, dynamic>>> ownerBusinesses(Portal portal, String? paired) async {
  final me = await portal.get('/v1/portal/me');
  final memberships = (me['memberships'] as List? ?? []).cast<_Row>();
  final allowed = memberships.where(
    (m) =>
        m['disabled'] != true &&
        ['owner', 'admin'].contains(m['role']) &&
        (paired == null || paired == m['business_id']),
  );
  return Future.wait(
    allowed.map((m) async {
      final response = await portal.get("/v1/portal/businesses/${m['business_id']}");
      return response['business'] as _Row;
    }),
  );
}

class OwnerTools extends StatefulWidget {
  const OwnerTools({super.key, required this.session, required this.portal, required this.businesses});
  final Session session;
  final Portal portal;
  final List<Map<String, dynamic>> businesses;
  @override
  State<OwnerTools> createState() => _OwnerToolsState();
}

class _OwnerToolsState extends State<OwnerTools> {
  late _Row business = widget.businesses.first;
  String get base => "/v1/portal/businesses/${business['id']}";
  List<_Row> outlets = [], cashiers = [];
  bool loading = true, failed = false, team = false;
  String query = '';
  String? focusOutlet;
  int request = 0;
  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load() async {
    final generation = ++request;
    setState(() {
      query = '';
      loading = true;
      failed = false;
    });
    try {
      final result = await Future.wait([widget.portal.get('$base/outlets'), widget.portal.get('$base/members')]);
      if (!mounted || generation != request) return;
      setState(() {
        outlets = (result.first['outlets'] as List? ?? []).cast<_Row>();
        cashiers = (result.last['members'] as List? ?? []).cast<_Row>().where((m) => m['role'] == 'cashier').toList();
      });
    } catch (e) {
      if (mounted && generation == request) {
        setState(() => failed = true);
        showError(context, e);
      }
    } finally {
      if (mounted && generation == request) setState(() => loading = false);
    }
  }

  Future<void> editOutlet([_Row? outlet]) async {
    final saved = await Navigator.push<_Row>(
      context,
      MaterialPageRoute(builder: (_) => _OutletEditor(widget.portal, base, outlet)),
    );
    if (!mounted || saved == null) return;
    final s = widget.session;
    if (saved['id'] == s.me['outlet_id']) s.refreshMe();
    setState(() {
      query = '';
      focusOutlet = saved['id'];
    });
    toast(context, 'Outlet ${saved['name']} disimpan');
    await load();
  }

  Future<void> editCashier({_Row? cashier, String? outletId}) async {
    final selected =
        outletId ?? focusOutlet ?? widget.session.me['outlet_id'] ?? (outlets.length == 1 ? outlets.first['id'] : null);
    final saved = await Navigator.push<bool>(
      context,
      MaterialPageRoute(builder: (_) => _CashierEditor(widget.portal, base, outlets, cashier, selected)),
    );
    if (!mounted || saved != true) return;
    toast(context, 'Kasir disimpan');
    setState(() {
      team = true;
      query = '';
      focusOutlet = null;
    });
    await load();
    if (widget.session.me['outlet_id'] != null) {
      try {
        await widget.session.people();
      } on ApiError {
        if (mounted) toast(context, 'Kasir disimpan. Muat ulang daftar saat tersambung.');
      }
    }
  }

  List<String> assigned(_Row m) => (m['scope_outlet_ids'] as List? ?? []).cast<String>();
  String cashierDetails(_Row m) => [
    if (m['disabled'] == true) 'Nonaktif',
    if (m['email'] != null) m['email'],
    if (m['has_pin'] == true) 'PIN aktif',
    ...outlets.where((o) => assigned(m).contains(o['id'])).map((o) => o['name']),
  ].join(' · ');

  String? issuing;
  Future<void> issueCode(_Row outlet) async {
    if (issuing != null) return;
    setState(() => issuing = outlet['id']);
    try {
      final result = await widget.portal.post("$base/outlets/${outlet['id']}/pairing-codes", {'mode': 'cashier'});
      if (!mounted) return;
      await showDialog<void>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text("HP kasir · ${outlet['name']}"),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text('Di HP baru, pilih Buka kasir → Pakai kode dari pemilik.'),
                const SizedBox(height: 20),
                FittedBox(
                  child: Text(
                    result['code'],
                    style: const TextStyle(
                      fontFamily: mono,
                      fontWeight: FontWeight.bold,
                      fontSize: 30,
                      letterSpacing: 3,
                    ),
                  ),
                ),
                const SizedBox(height: 14),
                Text(
                  "Sekali pakai sampai ${hm(DateTime.parse(result['expires_at']))}. Tunjukkan hanya kepada petugas outlet ini.",
                  style: c.caption,
                ),
              ],
            ),
          ),
          actions: [TextButton(onPressed: () => Navigator.pop(c), child: const Text('Tutup'))],
        ),
      );
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => issuing = null);
    }
  }

  Widget outletRow(_Row o) {
    final current = o['id'] == widget.session.me['outlet_id'];
    final count = cashiers.where((m) => m['disabled'] != true && assigned(m).contains(o['id'])).length;
    return Panel(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.storefront_outlined, color: context.accentDeep),
              const SizedBox(width: 10),
              Expanded(child: Text(o['name'], style: T.heading)),
              IconButton(tooltip: 'Ubah outlet', onPressed: () => editOutlet(o), icon: const Icon(Icons.edit_outlined)),
            ],
          ),
          Text(
            [
              if (current) 'HP ini',
              _zones[o['time_zone']] ?? 'WIB',
              o['pro'] == true ? 'Pro' : 'Basic',
              '$count kasir aktif',
            ].join(' · '),
            style: context.caption,
          ),
          if ((o['address'] ?? '').isNotEmpty) Text(o['address']),
          const SizedBox(height: 10),
          OutlinedButton.icon(
            onPressed: () => editCashier(outletId: o['id']),
            icon: const Icon(Icons.person_add_alt),
            label: const Text('Tambah kasir di sini'),
          ),
          TextButton.icon(
            onPressed: issuing != null ? null : () => issueCode(o),
            icon: const Icon(Icons.phonelink_setup),
            label: Text(issuing == o['id'] ? 'Membuat kode…' : 'Kode HP kasir'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final rows = (team ? cashiers : outlets)
        .where((v) => "${v['name']} ${v['email'] ?? ''}".toLowerCase().contains(query))
        .toList();
    if (!team && focusOutlet != null) {
      final i = rows.indexWhere((o) => o['id'] == focusOutlet);
      if (i > 0) rows.insert(0, rows.removeAt(i));
    }
    final addCashier = team && outlets.isNotEmpty;
    return Scaffold(
      appBar: AppBar(
        title: const Text('Outlet & kasir'),
        actions: [TextButton(onPressed: () => Navigator.pop(context), child: const Text('Selesai'))],
      ),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: load,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.all(16),
            children: [
              if (widget.businesses.length == 1)
                Text(business['name'], style: T.title)
              else
                Wrap(
                  spacing: 8,
                  children: [
                    for (final b in widget.businesses)
                      ChoiceChip(
                        label: Text(b['name']),
                        selected: b == business,
                        onSelected: (_) {
                          business = b;
                          query = '';
                          focusOutlet = null;
                          team = false;
                          outlets = [];
                          cashiers = [];
                          load();
                        },
                      ),
                  ],
                ),
              const SizedBox(height: 16),
              if (loading)
                const LinearProgressIndicator()
              else if (failed)
                TextButton(onPressed: load, child: const Text('Muat ulang'))
              else ...[
                SegmentedButton<bool>(
                  showSelectedIcon: false,
                  segments: [
                    ButtonSegment(value: false, label: Text('Outlet (${outlets.length})')),
                    ButtonSegment(value: true, label: Text('Kasir (${cashiers.length})')),
                  ],
                  selected: {team},
                  onSelectionChanged: (v) => setState(() {
                    team = v.first;
                    query = '';
                    focusOutlet = null;
                  }),
                ),
                const SizedBox(height: 16),
                PrimaryButton(
                  icon: Icons.add,
                  label: addCashier ? 'Tambah kasir' : 'Tambah outlet',
                  onPressed: () => addCashier ? editCashier() : editOutlet(),
                ),
                const SizedBox(height: 12),
                if (outlets.isEmpty)
                  const Text('Buat outlet pertama, lalu tambahkan kasir.')
                else ...[
                  Text(
                    team
                        ? 'Kasir dengan PIN dapat masuk di HP yang sudah terpasang di outlet.'
                        : 'Tambahkan kasir, lalu buat kode untuk memasang HP di outlet yang sesuai.',
                    style: context.caption,
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    key: ValueKey((team, business['id'], request)),
                    decoration: InputDecoration(
                      prefixIcon: const Icon(Icons.search),
                      hintText: team ? 'Cari kasir' : 'Cari outlet',
                    ),
                    onChanged: (v) => setState(() => query = v.trim().toLowerCase()),
                  ),
                  const SizedBox(height: 12),
                  if (rows.isEmpty) Text(team && cashiers.isEmpty ? 'Belum ada kasir.' : 'Tidak ditemukan.'),
                  for (final row in rows)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: team
                          ? Panel(
                              padding: EdgeInsets.zero,
                              child: ListTile(
                                title: Text(row['name'], style: T.strong),
                                subtitle: Text(cashierDetails(row)),
                                trailing: const Icon(Icons.chevron_right),
                                onTap: () => editCashier(cashier: row),
                              ),
                            )
                          : outletRow(row),
                    ),
                ],
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _OutletEditor extends StatefulWidget {
  const _OutletEditor(this.portal, this.base, this.outlet);
  final Portal portal;
  final String base;
  final _Row? outlet;
  @override
  State<_OutletEditor> createState() => _OutletEditorState();
}

class _OutletEditorState extends State<_OutletEditor> {
  late String name = widget.outlet?['name'] ?? '',
      zone = widget.outlet?['time_zone'] ?? 'Asia/Jakarta',
      cutoff = widget.outlet?['business_day_cutoff'] ?? '00:00',
      address = widget.outlet?['address'] ?? '';
  bool busy = false;
  Future<void> save() async {
    if (busy) return;
    if (name.trim().isEmpty) return showError(context, 'Isi nama outlet.');
    final body = {'name': name.trim(), 'business_day_cutoff': cutoff};
    setState(() => busy = true);
    try {
      final path = '${widget.base}/outlets';
      final saved = widget.outlet == null
          ? await widget.portal.post(path, {...body, 'time_zone': zone})
          : await widget.portal.patch("$path/${widget.outlet!['id']}", {...body, 'address': address.trim()});
      if (mounted) Navigator.pop(context, saved);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> pickTime() async {
    final time = await showTimePicker(
      context: context,
      initialTime: TimeOfDay(hour: int.parse(cutoff.substring(0, 2)), minute: int.parse(cutoff.substring(3, 5))),
    );
    if (time != null && mounted) {
      setState(() => cutoff = "${time.hour.toString().padLeft(2, '0')}:${time.minute.toString().padLeft(2, '0')}");
    }
  }

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !busy,
    child: Scaffold(
      appBar: AppBar(title: Text(widget.outlet == null ? 'Tambah outlet' : 'Ubah outlet')),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            TextFormField(
              initialValue: name,
              decoration: const InputDecoration(labelText: 'Nama outlet', hintText: 'Contoh: Tebet'),
              onChanged: (v) => name = v,
            ),
            const SizedBox(height: 16),
            if (widget.outlet != null) ...[
              TextFormField(
                initialValue: address,
                decoration: const InputDecoration(labelText: 'Alamat struk'),
                onChanged: (v) => address = v,
              ),
              const SizedBox(height: 16),
              Text('Zona waktu · ${_zones[zone]}', style: T.strong),
            ] else ...[
              const Text('Zona waktu', style: T.strong),
              const SizedBox(height: 8),
              SegmentedButton<String>(
                showSelectedIcon: false,
                segments: [for (final e in _zones.entries) ButtonSegment(value: e.key, label: Text(e.value))],
                selected: {zone},
                onSelectionChanged: (v) => setState(() => zone = v.first),
              ),
              const SizedBox(height: 12),
              Text(
                'Outlet baru menggunakan paket Basic dan rekening pusat. Zona waktu tidak dapat diubah setelah disimpan.',
                style: context.caption,
              ),
            ],
            const SizedBox(height: 16),
            Panel(
              padding: EdgeInsets.zero,
              child: ListTile(
                title: const Text('Pergantian hari usaha'),
                subtitle: Text('$cutoff · ${_zones[zone]}'),
                trailing: const Icon(Icons.schedule),
                onTap: pickTime,
              ),
            ),
            const SizedBox(height: 20),
            PrimaryButton(label: 'Simpan outlet', busy: busy, onPressed: save),
          ],
        ),
      ),
    ),
  );
}

class _CashierEditor extends StatefulWidget {
  const _CashierEditor(this.portal, this.base, this.outlets, this.member, this.outletId);
  final Portal portal;
  final String base;
  final List<_Row> outlets;
  final _Row? member;
  final String? outletId;
  @override
  State<_CashierEditor> createState() => _CashierEditorState();
}

class _CashierEditorState extends State<_CashierEditor> {
  late final original = (widget.member?['scope_outlet_ids'] as List? ?? []).cast<String>().toSet();
  late final selected = widget.member != null ? {...original} : <String>{if (widget.outletId != null) widget.outletId!};
  late String name = widget.member?['name'] ?? '';
  String email = '', password = '', pin = '', query = '';
  bool busy = false, withEmail = false;
  late bool enabled = widget.member?['disabled'] != true;
  bool get create => widget.member == null;
  Future<void> save() async {
    if (busy) return;
    if (name.trim().isEmpty || selected.isEmpty) return showError(context, 'Isi nama dan pilih minimal satu outlet.');
    if (!withEmail && (create || pin.isNotEmpty) && !RegExp(r'^\d{4,6}$').hasMatch(pin)) {
      return showError(context, 'PIN harus 4–6 angka.');
    }
    if (withEmail && (!email.trim().contains('@') || (password.isNotEmpty && password.length < 8))) {
      return showError(context, 'Isi email dan password minimal 8 karakter.');
    }
    final changed = !setEquals(original, selected);
    final toggle = !create && enabled == (widget.member?['disabled'] == true);
    if (!create && (changed || toggle)) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text(toggle ? (enabled ? 'Aktifkan kasir?' : 'Nonaktifkan kasir?') : 'Ubah akses outlet?'),
          content: Text(
            !enabled
                ? 'Kasir tidak dapat masuk dan sesi aktifnya akan berakhir.'
                : 'Kasir hanya dapat bekerja di outlet terpilih. Perubahan penugasan akan mengakhiri sesi aktif.',
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Batal')),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Ubah akses')),
          ],
        ),
      );
      if (!mounted || confirmed != true) return;
    }
    final body = <String, dynamic>{
      if (create || name.trim() != widget.member?['name']) 'name': name.trim(),
      if (create) 'role': 'cashier',
      if (create || changed) 'outlet_ids': selected.toList(),
      if (!withEmail && pin.isNotEmpty) 'pin': pin,
      if (toggle) 'disabled': !enabled,
      if (withEmail) 'email': email.trim(),
      if (withEmail && password.isNotEmpty) 'password': password,
    };
    if (body.isEmpty) {
      Navigator.pop(context);
      return;
    }
    setState(() => busy = true);
    try {
      final path = '${widget.base}/members';
      if (create) {
        await widget.portal.post(path, body);
      } else {
        await widget.portal.patch("$path/${widget.member!['id']}", body);
      }
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) showError(context, e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !busy,
    child: Scaffold(
      appBar: AppBar(title: Text(create ? 'Tambah kasir' : 'Ubah kasir')),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            TextFormField(
              initialValue: name,
              decoration: const InputDecoration(labelText: 'Nama kasir'),
              onChanged: (v) => name = v,
            ),
            if (create) ...[
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Masuk dengan email'),
                subtitle: const Text('Untuk memasang HP baru secara mandiri.'),
                value: withEmail,
                onChanged: (v) => setState(() => withEmail = v),
              ),
              if (withEmail) ...[
                TextFormField(
                  key: const ValueKey('email'),
                  initialValue: email,
                  keyboardType: TextInputType.emailAddress,
                  decoration: const InputDecoration(labelText: 'Email kasir'),
                  onChanged: (v) => email = v,
                ),
                const SizedBox(height: 12),
                TextFormField(
                  key: const ValueKey('password'),
                  initialValue: password,
                  obscureText: true,
                  decoration: const InputDecoration(labelText: 'Password awal', helperText: 'Minimal 8 karakter'),
                  onChanged: (v) => password = v,
                ),
              ],
            ] else if (widget.member?['email'] != null)
              Text(widget.member!['email'], style: context.caption),
            const SizedBox(height: 12),
            if (!create)
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                value: enabled,
                onChanged: (v) => setState(() => enabled = v),
                title: const Text('Akses kasir aktif'),
              ),
            if (withEmail)
              Text(
                'Kasir membuat PIN saat masuk pertama kali. Kosongkan password jika email sudah terdaftar.',
                style: context.caption,
              )
            else
              TextFormField(
                key: const ValueKey('pin'),
                initialValue: pin,
                obscureText: true,
                keyboardType: TextInputType.number,
                inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                maxLength: 6,
                decoration: InputDecoration(
                  labelText: create ? 'PIN kasir' : 'PIN baru',
                  helperText: create && !withEmail
                      ? '4–6 angka untuk HP yang sudah terpasang'
                      : 'Kosongkan jika tidak diperlukan',
                ),
                onChanged: (v) => pin = v,
              ),
            const SizedBox(height: 10),
            Text('Akses outlet · ${selected.length} dipilih', style: T.heading),
            const SizedBox(height: 8),
            if (widget.outlets.length > 4)
              TextField(
                decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Cari outlet'),
                onChanged: (v) => setState(() => query = v.toLowerCase().trim()),
              ),
            for (final o in widget.outlets.where((o) => o['name'].toString().toLowerCase().contains(query)))
              CheckboxListTile(
                key: ValueKey<String>(o['id']),
                contentPadding: EdgeInsets.zero,
                title: Text(o['name']),
                value: selected.contains(o['id']),
                onChanged: (v) => setState(() {
                  if (v == true) {
                    selected.add(o['id']);
                  } else {
                    selected.remove(o['id']);
                  }
                }),
              ),
            const SizedBox(height: 16),
            PrimaryButton(label: 'Simpan kasir', busy: busy, onPressed: save),
          ],
        ),
      ),
    ),
  );
}
