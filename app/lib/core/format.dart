/// Rupiah without decimals: 25000 -> "Rp 25.000".
String rupiah(num v, {bool symbol = true}) {
  final neg = v < 0;
  final s = v.abs().round().toString();
  final b = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 == 0) b.write('.');
    b.write(s[i]);
  }
  return '${neg ? '−' : ''}${symbol ? 'Rp ' : ''}$b';
}

const _months = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];

String two(int n) => n.toString().padLeft(2, '0');

/// Local time "10:42".
String hm(DateTime t) {
  final l = t.toLocal();
  return '${two(l.hour)}:${two(l.minute)}';
}

/// "12 Des 2026, 10:42:18".
String fullTime(DateTime t) {
  final l = t.toLocal();
  return '${l.day} ${_months[l.month - 1]} ${l.year}, ${two(l.hour)}:${two(l.minute)}:${two(l.second)}';
}

String issuerLabel(String issuer) {
  const names = {
    'gopay': 'GoPay',
    'dana': 'DANA',
    'ovo': 'OVO',
    'shopeepay': 'ShopeePay',
    'airpay shopee': 'ShopeePay',
    'linkaja': 'LinkAja',
    'bca': 'BCA',
    'bri': 'BRI',
    'bni': 'BNI',
    'mandiri': 'Mandiri',
  };
  final k = issuer.toLowerCase();
  return names[k] ?? (issuer.isEmpty ? 'QRIS' : issuer);
}
