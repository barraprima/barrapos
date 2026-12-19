# Generates the v2 mockups (static HTML) from small templates.
import pathlib
OUT = pathlib.Path(__file__).parent
I = {
 'kasir': '<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M8 7h8M8 11h2M12 11h2M16 11h0M8 15h2M12 15h2M16 15h0"/>',
 'pesanan': '<path d="M6 3h12v18l-3-2-3 2-3-2-3 2z"/><path d="M9 8h6M9 12h6"/>',
 'shift': '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
 'ringkasan': '<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
 'lainnya': '<circle cx="5" cy="12" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="19" cy="12" r="1.5"/>',
 'transaksi': '<path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/>',
 'meja': '<path d="M4 9h16M6 9v10M18 9v10M3 9l2-4h14l2 4"/>',
 'sound': '<path d="M11 5 6 9H3v6h3l5 4zM15.5 8.5a5 5 0 0 1 0 7M18.5 6a9 9 0 0 1 0 12"/>',
 'search': '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
 'back': '<path d="M15 18l-6-6 6-6"/>',
 'check': '<path d="M5 12.5 10 17l9-10"/>',
 'printer': '<path d="M6 9V3h12v6M6 18H4v-7h16v7h-2M7 14h10v7H7z"/>',
 'plus': '<path d="M12 5v14M5 12h14"/>',
 'bolt': '<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>',
 'cash': '<rect x="3" y="6" width="18" height="12" rx="2"/><circle cx="12" cy="12" r="2.5"/>',
 'arrow': '<path d="M5 12h14M13 6l6 6-6 6"/>',
 'lock': '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
 'user': '<circle cx="12" cy="8" r="4"/><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
 'phone': '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
 'qr': '<path d="M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2M18 14h2v2M14 18h2v2M18 20h2"/>',
 'tag': '<path d="M3 12V3h9l9 9-9 9z"/><circle cx="7.5" cy="7.5" r="1.5"/>',
 'kitchen': '<path d="M6 13a6 6 0 0 1 12 0zM4 13h16M8 17h8M12 7V4"/>',
 'alert': '<path d="M12 3 2 20h20zM12 10v4M12 17h.01"/>',
 'chev': '<path d="m9 18 6-6-6-6"/>',
 'camera': '<path d="M4 7h4l2-3h4l2 3h4v13H4z"/><circle cx="12" cy="13" r="3.5"/>',
 'users': '<circle cx="9" cy="8" r="3.5"/><path d="M2 20c1-3.5 3.8-5.5 7-5.5s6 2 7 5.5M16 4.5a3.5 3.5 0 0 1 0 7M22 20c-.6-2.6-2.2-4.4-4.4-5.2"/>',
 'store': '<path d="M3 9l2-5h14l2 5M4 9v11h16V9M9 20v-6h6v6M3 9h18"/>',
 'shield': '<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6z"/>',
}
def ic(n, s=24, c="currentColor", w=1.8): return f'<svg width="{s}" height="{s}" viewBox="0 0 24 24" fill="none" stroke="{c}" stroke-width="{w}" stroke-linecap="round" stroke-linejoin="round">{I[n]}</svg>'
def amt(v, size=32, color=None):
    st = f'font-size:{size}px' + (f';color:{color}' if color else '')
    return f'<span class="amt" style="{st}"><span class="rp"{" style=color:inherit;opacity:.8" if color else ""}>Rp</span>{v}</span>'
STATUS = '<div class="status"><span class="tnum">09:41</span><span>▂▄▆ ▮</span></div>'
def tabs(on, pro=True, owner=True, badge=None):
    items = [('kasir','Kasir'), ('pesanan','Pesanan') if pro else ('transaksi','Transaksi'), ('shift','Shift')] + ([('ringkasan','Ringkasan')] if owner else []) + [('lainnya','Lainnya')]
    out = ''
    for k, l in items:
        b = f'<span class="badge">{badge}</span>' if badge and k == 'pesanan' else ''
        out += f'<div class="{"on" if k==on else ""}"><span style="position:relative">{ic(k)}{b}</span>{l}</div>'
    return f'<div class="tabs">{out}</div>'
def hdr(title, sub='', right='', back=False):
    b = f'<div style="margin-left:-4px">{ic("back",26)}</div>' if back else ''
    s = f'<div class="s">{sub}</div>' if sub else ''
    return f'<div class="hdr">{b}<div class="grow"><div class="t">{title}</div>{s}</div>{right}</div>'
SOUND = f'<span class="pill paid">{ic("sound",15,"#15803D",2)} Suara aktif</span>'
def page(name, title, body, kind='phone'):
    (OUT / f'{name}.html').write_text(f'<!doctype html><html lang="id"><head><meta charset="utf-8"><title>{title}</title><link rel="stylesheet" href="tokens.css"></head><body><div class="{kind}">{body}</div></body></html>')
SCREENS = []
def screen(name, title, group, body, kind='phone'):
    page(name, title, body, kind); SCREENS.append((name, title, group, kind))

# ---------------- Entry ----------------
screen('00-buka', 'Buka aplikasi (HP baru)', 'Mulai', STATUS + f'''
<div style="padding:40px 24px 24px;flex:1;display:flex;flex-direction:column">
 <div class="logo" style="width:56px;height:56px;font-size:26px">B</div>
 <div class="g" style="font-size:32px;font-weight:800;line-height:1.08;letter-spacing:-.6px;margin-top:8px">Kasir dan soundbox QRIS di HP Anda.</div>
 <p style="color:var(--ink2);margin-top:10px">Setiap pembayaran QRIS diumumkan dengan suara. Bukan screenshot.</p>
 <div style="flex:1"></div>
 <div class="card" style="padding:18px;margin-bottom:12px">
  <div style="display:flex;gap:12px;align-items:center">{ic('store',26,'#FF6100')}<div class="grow"><div class="g" style="font-size:18px;font-weight:700">Saya pemilik usaha</div><div style="color:var(--ink2);font-size:14px">Daftarkan usaha, 5 menit</div></div>{ic('chev',22,'#A8A29E')}</div>
 </div>
 <div class="card" style="padding:18px">
  <div style="display:flex;gap:12px;align-items:center">{ic('user',26,'#17181C')}<div class="grow"><div class="g" style="font-size:18px;font-weight:700">Saya sudah punya akun</div><div style="color:var(--ink2);font-size:14px">Kasir, manajer, atau pemilik: masuk dengan email</div></div>{ic('chev',22,'#A8A29E')}</div>
 </div>
 <p style="color:var(--ink2);font-size:13px;text-align:center;margin-top:16px">Kasir baru? Minta akun ke pemilik atau manajer outlet.</p>
</div>''')

def box(x, y, w, title, sub, kind=''):
    bg = {'start':'var(--ink)','end':'var(--paid-soft)','acc':'var(--accent-soft)'}.get(kind,'var(--surface)')
    col = '#fff' if kind=='start' else 'var(--ink)'
    bd = {'end':'#BFE3C9','acc':'var(--accent)'}.get(kind,'var(--line)')
    sc = '#d6d3d1' if kind=='start' else 'var(--ink2)'
    return f'<div style="position:absolute;left:{x}px;top:{y}px;width:{w}px;background:{bg};color:{col};border:1.5px solid {bd};border-radius:14px;padding:12px 14px"><div class="g" style="font-weight:700;font-size:16px">{title}</div><div style="font-size:13px;color:{sc};margin-top:2px">{sub}</div></div>'
def arrow(x1, y1, x2, y2, label='', lx=None, ly=None):
    lx = (x1+x2)/2+8 if lx is None else lx
    ly = (y1+y2)/2+4 if ly is None else ly
    lab = f'<text x="{lx}" y="{ly}" font-size="12.5" fill="#57534E" font-family="IBM Plex Sans">{label}</text>' if label else ''
    return f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="#A8A29E" stroke-width="1.8" marker-end="url(#a)"/>{lab}'
ARROWS = ''.join([
  arrow(250,144,250,168),
  arrow(200,232,140,298,'HP baru',lx=60,ly=268), arrow(300,232,640,298,'HP sudah terpasang di outlet',lx=420,ly=252),
  arrow(140,392,140,418,'pemilik baru',lx=56,ly=410), arrow(220,368,390,418,'punya akun',lx=318,ly=388),
  arrow(140,484,140,534), arrow(140,600,140,650),
  arrow(390,484,390,534,'akses > 1 outlet',lx=398,ly=513), arrow(390,600,390,650,'belum punya PIN',lx=398,ly=629),
  arrow(640,368,640,418),
  arrow(140,716,140,762), arrow(390,716,390,762), arrow(640,484,640,762,'PIN benar',lx=648,ly=620),
])
screen('00-alur', 'Alur masuk (peta)', 'Mulai', f'''<div style="position:relative;flex:1;padding:24px">
 <div class="g" style="position:absolute;left:24px;top:20px;font-size:24px;font-weight:800">Pintu masuk aplikasi</div>
 <div style="position:absolute;left:24px;top:54px;color:var(--ink2);font-size:14px">Satu akun per orang. HP terpasang di satu outlet. PIN untuk ganti orang di HP itu.</div>
 <svg width="1194" height="834" style="position:absolute;left:0;top:0"><defs><marker id="a" markerWidth="10" markerHeight="10" refX="8" refY="5" orient="auto"><path d="M0 0 10 5 0 10z" fill="#A8A29E"/></marker></defs>{ARROWS}</svg>
 {box(150,96,200,'Buka aplikasi','',"start")}
 {box(150,168,200,'HP ini sudah terpasang?','dicek otomatis')}
 {box(40,298,200,'Buka aplikasi (HP baru)','pemilik baru / punya akun')}
 {box(40,418,200,'Daftar','nama, email, password')}
 {box(40,534,200,'Usaha & paket','outlet pertama, Basic / Pro')}
 {box(40,650,200,'Buat PIN','4–6 angka')}
 {box(290,418,200,'Masuk','email + password')}
 {box(290,534,200,'Pilih outlet','HP ini dipasang di outlet itu')}
 {box(290,650,200,'Buat PIN','sekali, berlaku di semua HP')}
 {box(540,298,200,'Siapa yang bertugas?','orang yang boleh di outlet ini','acc')}
 {box(540,418,200,'PIN','5 salah = kunci 5 menit')}
 <div style="position:absolute;left:40px;top:762px;width:700px;background:var(--paid-soft);border:1.5px solid #BFE3C9;border-radius:14px;padding:12px 16px;display:flex;gap:10px;align-items:center"><div class="g" style="font-weight:700;font-size:16px">Buka shift</div><div style="color:var(--ink2);font-size:13px">bila belum ada shift terbuka di HP ini</div><div style="flex:1"></div>{ic('arrow',20,'#15803D',2)}<div class="g" style="font-weight:700;font-size:16px;color:var(--paid)">Kasir siap jualan</div></div>
 <div style="position:absolute;left:780px;top:96px;width:380px" class="card pad">
  <div class="g" style="font-weight:700;font-size:16px;margin-bottom:6px">Aturan</div>
  <div style="font-size:14px;color:var(--ink2);line-height:1.6">
  • HP terpasang tetap mengumumkan pembayaran walau tidak ada yang masuk.<br>
  • Kasir tidak bisa daftar sendiri: akunnya dibuat pemilik / manajer (Tim).<br>
  • Email + password hanya untuk HP baru, lupa PIN, dan portal.<br>
  • Kasir hanya memakai aplikasi, tidak bisa membuka portal.<br>
  • Kunci otomatis (opsional): minta PIN setelah 5/15/30 menit diam.<br>
  • Pindah outlet: masuk dengan email di HP itu, HP pindah ke outlet baru.<br>
  • Lupa PIN: masuk dengan email, atau pemilik mengatur ulang PIN.
  </div></div>
</div>''', 'tablet')

screen('01-daftar', 'Daftar (pemilik)', 'Mulai', STATUS + f'''
<div style="padding:28px 24px;flex:1;display:flex;flex-direction:column">
 <div class="logo">B</div>
 <div class="g" style="font-size:30px;font-weight:800;line-height:1.1;letter-spacing:-.5px">Terima QRIS,<br>dengar setiap rupiah.</div>
 <p style="color:var(--ink2);margin:12px 0 22px">Daftar dalam 5 menit. HP ini langsung jadi kasir dan soundbox.</p>
 <div class="label" style="margin-left:0">Langkah 1 dari 3 · Akun</div>
 <div style="display:flex;flex-direction:column;gap:10px">
  <div class="input" style="color:var(--ink)">Sari Wulandari</div>
  <div class="input" style="color:var(--ink)">sari@kopisenja.id</div>
  <div class="input">Password (min. 8 karakter)</div>
 </div>
 <div style="flex:1"></div>
 <div class="btn p">Lanjut</div>
 <p style="text-align:center;margin-top:14px;color:var(--ink2)">Sudah punya akun? <b style="color:var(--accent-deep)">Masuk</b></p>
</div>''')

screen('02-usaha', 'Usaha & paket', 'Mulai', STATUS + hdr('Usaha Anda', 'Langkah 2 dari 3', back=True) + f'''
<div class="body">
 <div style="display:flex;flex-direction:column;gap:10px">
  <div class="input" style="color:var(--ink)">Kopi Senja</div>
  <div class="input" style="color:var(--ink)">Outlet pertama: Tebet</div>
 </div>
 <div class="label">Pilih paket</div>
 <div class="card pad" style="margin-bottom:10px">
  <div style="display:flex;align-items:center;gap:10px"><div class="grow"><div class="g" style="font-size:18px;font-weight:700">Basic</div><div class="m" style="color:var(--ink2);font-size:13px">Soundbox QRIS, kasir nominal, shift & kas</div></div><div class="g" style="font-weight:700">Rp49rb<span style="font-size:12px;color:var(--ink2);font-weight:500">/bln</span></div></div>
 </div>
 <div class="card pad" style="border:2px solid var(--accent);background:var(--accent-soft)">
  <div style="display:flex;align-items:center;gap:10px"><div class="grow"><div class="g" style="font-size:18px;font-weight:700">Pro <span class="pill acc" style="background:#fff">30 hari gratis</span></div><div style="color:var(--ink2);font-size:13px;margin-top:2px">Menu, open bill & meja, pesanan QR meja, struk & printer, laporan produk</div></div><div class="g" style="font-weight:700">Rp149rb<span style="font-size:12px;color:var(--ink2);font-weight:500">/bln</span></div></div>
 </div>
 <p style="color:var(--ink2);font-size:13px;margin-top:12px">Bisa pindah paket kapan saja. Data tidak hilang.</p>
</div>
<div style="padding:16px"><div class="btn p">Coba Pro gratis</div></div>''')

screen('03-pin-buat', 'Buat PIN', 'Mulai', STATUS + hdr('Buat PIN Anda', 'Langkah 3 dari 3', back=True) + f'''
<div class="body" style="display:flex;flex-direction:column">
 <p style="color:var(--ink2)">PIN untuk masuk cepat di HP outlet. Email dan password hanya untuk HP baru atau portal.</p>
 <div style="display:flex;justify-content:center;gap:16px;margin:36px 0">{''.join(f'<div style="width:16px;height:16px;border-radius:50%;background:{"var(--ink)" if i<4 else "transparent"};border:2px solid {"var(--ink)" if i<4 else "var(--line)"}"></div>' for i in range(6))}</div>
 <div style="flex:1"></div>
 <div class="keys">{''.join(f'<div>{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','',  '0','⌫'])}</div>
 <div class="btn p" style="margin:12px 0 16px">Simpan PIN</div>
</div>''')

screen('04-siap', 'HP siap', 'Mulai', STATUS + f'''
<div style="padding:28px 24px;flex:1;display:flex;flex-direction:column">
 <div style="width:64px;height:64px;border-radius:50%;background:var(--paid-soft);display:flex;align-items:center;justify-content:center">{ic('check',34,'#15803D',2.4)}</div>
 <div class="g" style="font-size:28px;font-weight:800;margin-top:18px;letter-spacing:-.4px">HP ini siap jadi kasir</div>
 <p style="color:var(--ink2);margin-top:6px">Kopi Senja · Tebet</p>
 <div class="card" style="margin-top:22px">
  <div class="row">{ic('sound',22,'#15803D')}<div class="grow"><div class="n">Suara pengumuman</div><div class="m">Volume 80%, tidak senyap</div></div><span class="pill paid">OK</span></div>
  <div class="row">{ic('shield',22,'#15803D')}<div class="grow"><div class="n">Tetap aktif di latar</div><div class="m">Optimasi baterai dikecualikan</div></div><span class="pill paid">OK</span></div>
  <div class="row">{ic('qr',22,'#B45309')}<div class="grow"><div class="n">QRIS</div><div class="m">Sedang disiapkan tim BarraPOS · 1–2 hari kerja</div></div><span class="pill wait">Proses</span></div>
 </div>
 <p style="color:var(--ink2);font-size:13px;margin-top:12px">Sambil menunggu QRIS, Anda sudah bisa mencatat penjualan tunai.</p>
 <div style="flex:1"></div>
 <div class="btn" style="margin-bottom:10px">{ic('users',20)} Tambah kasir</div>
 <div class="btn p">Mulai jualan</div>
</div>''')

PEOPLE = [('RW','Rina','Kasir'),('BS','Budi','Kasir'),('MS','Mira','Manajer'),('SW','Sari','Pemilik')]
screen('05-siapa', 'Siapa yang bertugas', 'Mulai', STATUS + f'''
<div style="padding:18px 20px 8px"><div class="g" style="font-size:26px;font-weight:800;letter-spacing:-.4px">Siapa yang bertugas?</div><div style="color:var(--ink2)">Kopi Senja · Tebet · {SOUND}</div></div>
<div class="body" style="padding-top:12px">
 <div class="grid2">{''.join(f'<div class="card" style="padding:18px 14px;display:flex;flex-direction:column;align-items:center;gap:8px"><div class="av" style="width:56px;height:56px;font-size:18px">{a}</div><div style="font-weight:600;font-size:16px">{n}</div><div style="font-size:12px;color:var(--ink2)">{r}</div></div>' for a,n,r in PEOPLE)}</div>
 <div class="card" style="margin-top:14px;padding:12px 16px;display:flex;gap:10px;align-items:center;background:var(--s2);border:0">{ic('lock',20,'#57534E')}<div style="font-size:13px;color:var(--ink2)">Shift Rina masih terbuka sejak 07:02. Pembayaran tetap diumumkan.</div></div>
</div>
<div style="padding:16px;text-align:center;color:var(--accent-deep);font-weight:600">Masuk dengan email</div>''')

screen('06-pin', 'PIN', 'Mulai', STATUS + f'''
<div style="padding:10px 16px;display:flex;align-items:center;gap:10px">{ic('back',26)}<div class="av">RW</div><div class="grow"><div style="font-weight:700">Rina</div><div style="font-size:13px;color:var(--ink2)">Kasir · Tebet</div></div></div>
<div class="body" style="display:flex;flex-direction:column">
 <div style="text-align:center;margin-top:40px;color:var(--ink2)">Masukkan PIN</div>
 <div style="display:flex;justify-content:center;gap:16px;margin:18px 0">{''.join(f'<div style="width:16px;height:16px;border-radius:50%;background:{"var(--ink)" if i<2 else "transparent"};border:2px solid {"var(--ink)" if i<4 else "var(--line)"}"></div>' for i in range(6))}</div>
 <div style="text-align:center;font-size:13px;color:var(--problem);visibility:hidden">PIN salah. Sisa 3 kali coba.</div>
 <div style="flex:1"></div>
 <div class="keys" style="margin-bottom:20px">{''.join(f'<div>{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','','0','⌫'])}</div>
</div>''')

# ---------------- Kasir ----------------
screen('10-basic', 'Kasir Basic', 'Kasir', STATUS + hdr('Kopi Senja · Tebet', 'Rina · shift 07:02', f'<div class="av">RW</div>') + f'''
<div class="body">
 <div class="card pad">
  <div style="display:flex;justify-content:space-between;align-items:center"><span style="color:var(--ink2)">Nominal</span>{SOUND}</div>
  <div style="margin:6px 0 10px">{amt('25.000',44)}</div>
  <div class="input">Catatan (opsional): Meja 4, 2 kopi susu</div>
 </div>
 <div class="keys" style="margin-top:12px">{''.join(f'<div>{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','000','0','⌫'])}</div>
 <div style="display:flex;gap:10px;margin-top:12px"><div class="btn" style="flex:2">{ic('cash',20)} Tunai</div><div class="btn p" style="flex:3">{ic('qr',20,'#fff')} QRIS</div></div>
</div>''' + tabs('kasir', pro=False))

MENU = [('Kopi Susu Senja','22.000',2),('Americano','20.000',0),('Cappuccino','26.000',0),('Caffe Latte','26.000',0),('Es Teh Manis','8.000',0),('Matcha Latte','28.000',-1),('Croissant','24.000',1)]
EXTRA = [('Roti Bakar','18.000',0),('Kentang Goreng','20.000',0),('Pisang Goreng','15.000',0),('Nasi Goreng Senja','32.000',0),('Mie Goreng','28.000',0),('Teh Tarik','15.000',0),('Lemon Tea','16.000',0),('Air Mineral','6.000',0)]
def tiles(cols=2, fast=False):
    menu = MENU + (EXTRA if cols > 2 else [])
    t = f'<div class="tile fast">{ic("bolt",20,"#FF6100",2)}<div><div class="n">Tagih cepat</div><div class="p">Nominal bebas</div></div></div>' if fast else ''
    for n,p,q in menu:
        cls = 'sel' if q>0 else ('out' if q<0 else '')
        badge = f'<div class="q">{q}</div>' if q>0 else ('<span class="pill off" style="position:absolute;top:10px;right:10px">Habis</span>' if q<0 else '')
        t += f'<div class="tile {cls}"><div class="n" style="padding-right:{56 if q<0 else 26}px">{n}</div><div class="p">Rp {p}</div>{badge}</div>'
    return f'<div style="display:grid;grid-template-columns:repeat({cols},1fr);gap:10px">{t}</div>'
def MODE(on): return f'<div class="seg" style="margin-bottom:12px"><div class="{"on" if on=="menu" else ""}">{ic("pesanan",16)} Menu</div><div class="{"on" if on=="nom" else ""}">{ic("kasir",16)} Nominal</div></div>'.replace('<svg','<svg style="vertical-align:-3px;margin-right:4px"')
CHIPS = '<div class="chips"><span class="chip on">Favorit</span><span class="chip">Kopi</span><span class="chip">Non-kopi</span><span class="chip">Makanan</span><span class="chip">Snack</span></div>'
screen('11-pro-menu', 'Kasir Pro: menu', 'Kasir', STATUS + hdr('Kopi Senja · Tebet', 'Rina · Meja 4', f'<div style="color:var(--ink2)">{ic("search",24)}</div><div class="av">RW</div>') + f'''
<div class="body">{MODE('menu')}{CHIPS}{tiles()}</div>
<div class="cartbar"><div class="grow"><div style="font-size:12px;color:#d6d3d1">3 item · Meja 4</div><div class="amt" style="font-size:22px;color:#fff"><span class="rp" style="color:#d6d3d1">Rp</span>68.000</div></div><div style="font-weight:700;display:flex;align-items:center;gap:6px">Lanjut {ic('arrow',20,'#FF6100',2.2)}</div></div>
''' + tabs('pesanan' if False else 'kasir', badge='2'))

screen('12-nominal', 'Kasir Pro: mode Nominal', 'Kasir', STATUS + hdr('Kopi Senja · Tebet', 'Rina', '<div class="av">RW</div>') + f'''
<div class="body">{MODE('nom')}
 <div class="card pad">
  <div style="display:flex;justify-content:space-between;align-items:center"><span style="color:var(--ink2)">Nominal</span>{SOUND}</div>
  <div style="margin:4px 0 10px">{amt('15.000',44)}</div>
  <div class="input">Catatan (opsional): titip parkir</div>
 </div>
 <div class="keys" style="margin-top:12px">{''.join(f'<div style="height:58px">{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','000','0','⌫'])}</div>
 <div style="display:flex;gap:10px;margin-top:12px"><div class="btn" style="flex:2">{ic('cash',20)} Tunai</div><div class="btn p" style="flex:3">{ic('qr',20,'#fff')} QRIS</div></div>
 <div style="text-align:center;margin-top:10px;color:var(--accent-deep);font-weight:600;font-size:14px">+ Masukkan ke pesanan</div>
</div>''' + tabs('kasir', badge='2'))

screen('13-opsi', 'Pilih varian', 'Kasir', STATUS + hdr('Kopi Senja · Tebet', 'Rina') + f'<div class="body">{MODE("menu")}{CHIPS}{tiles()}</div>' + tabs('kasir') + f'''
<div class="scrim"></div>
<div class="sheet"><div class="grab"></div>
 <div style="display:flex"><div class="grow"><div class="g" style="font-size:20px;font-weight:700">Kopi Susu Senja</div><div style="color:var(--ink2)">Rp 22.000</div></div></div>
 <div class="label" style="margin-left:0">Suhu · wajib</div>
 <div style="display:flex;gap:8px"><span class="chip on">Es</span><span class="chip">Panas</span></div>
 <div class="label" style="margin-left:0">Gula</div>
 <div style="display:flex;gap:8px"><span class="chip on">Less sugar</span><span class="chip">No sugar</span></div>
 <div class="label" style="margin-left:0">Tambahan · maks 2</div>
 <div style="display:flex;gap:8px"><span class="chip">Extra shot +5.000</span><span class="chip">Oat milk +6.000</span></div>
 <div class="input" style="margin-top:14px">Catatan untuk dapur</div>
 <div style="display:flex;gap:10px;align-items:center;margin-top:14px"><div class="btn sm" style="width:44px;height:44px;padding:0">–</div><div class="g" style="font-size:20px;font-weight:700;width:24px;text-align:center">1</div><div class="btn sm" style="width:44px;height:44px;padding:0">+</div><div class="btn p grow">Tambah · Rp 22.000</div></div>
</div>''')

BILL_LINES = [('2','Kopi Susu Senja','Es · Less sugar','44.000'),('1','Croissant','Dipanaskan','24.000')]
def bill_lines():
    return ''.join(f'<div style="display:flex;gap:10px;padding:10px 0;border-top:1px solid var(--line)"><div class="g" style="font-weight:700;width:22px">{q}×</div><div class="grow"><div style="font-weight:600">{n}</div><div style="font-size:13px;color:var(--ink2)">{o}</div></div><div class="tnum" style="font-weight:600">{a}</div></div>' for q,n,o,a in BILL_LINES)
TOT = '''<div class="kv"><span>Subtotal</span><span>68.000</span></div><div class="kv"><span>Service 5%</span><span>3.400</span></div><div class="kv"><span>PB1 10%</span><span>7.140</span></div>'''
screen('14-bill', 'Tagihan', 'Kasir', STATUS + hdr('Pesanan baru', '', '<span class="chip" style="color:var(--ink)">Meja 4</span>', back=True) + f'''
<div class="body">
 <div class="seg"><div class="on">Makan di sini</div><div>Bawa pulang</div></div>
 <div class="card" style="padding:4px 16px;margin-top:12px">{bill_lines().replace('border-top:1px solid var(--line)','border-top:1px solid var(--line)',1)}<div style="padding:12px 0;border-top:1px solid var(--line);color:var(--accent-deep);font-weight:600;display:flex;gap:6px;align-items:center">{ic('tag',18,'#C2410C')} Tambah diskon</div></div>
 <div class="card pad" style="margin-top:12px">{TOT}<div class="hr"></div><div style="display:flex;justify-content:space-between;align-items:baseline"><span style="font-weight:700">Total</span>{amt('78.540',30)}</div></div>
</div>
<div style="padding:16px;display:flex;gap:10px"><div class="btn" style="flex:1">Simpan ke meja</div><div class="btn p" style="flex:1.2">Bayar</div></div>''')

screen('15-bayar', 'Bayar', 'Kasir', STATUS + hdr('Pesanan baru', '', back=True) + '<div class="body"></div>' + f'''
<div class="scrim"></div>
<div class="sheet" style="top:110px"><div class="grab"></div>
 <div style="color:var(--ink2)">Total bayar · A-0142 · Meja 4</div>
 <div style="margin:4px 0 14px">{amt('78.540',44)}</div>
 <div class="seg"><div class="on">QRIS</div><div>Tunai</div><div>Split</div></div>
 <div class="card" style="margin-top:14px;padding:18px;display:flex;flex-direction:column;align-items:center">
  <div style="width:220px;height:220px;background:repeating-conic-gradient(var(--ink) 0 25%,#fff 0 50%) 0 0/22px 22px;border-radius:6px;outline:10px solid #fff;outline-offset:-10px"></div>
  <div style="margin-top:12px;font-weight:600">Kopi Senja · Tebet</div>
  <div style="font-size:13px;color:var(--ink2);margin-top:2px"><span class="dot" style="color:var(--accent)"></span> Menunggu pembayaran · <b class="tnum" style="color:var(--ink)">04:32</b></div>
 </div>
 <div class="card" style="margin-top:12px;padding:12px 14px;background:var(--wait-soft);border-color:#F6DFB5;color:var(--wait);font-size:14px;display:flex;gap:10px">{ic('alert',20,'#B45309')} Jangan terima screenshot. Lunas hanya setelah HP berbunyi.</div>
 <div style="display:flex;gap:10px;margin-top:14px"><div class="btn" style="flex:1">Batalkan</div><div class="btn" style="flex:1">Cek status</div></div>
</div>''')

screen('16-lunas', 'Lunas', 'Kasir', f'''<div style="background:var(--paid);color:#fff;padding:0 0 26px">{STATUS.replace('class="status"','class="status" style="color:#fff"')}
 <div style="padding:20px 24px 0;display:flex;flex-direction:column;align-items:center;text-align:center">
  <div style="width:72px;height:72px;border-radius:50%;background:#fff;display:flex;align-items:center;justify-content:center">{ic('check',40,'#15803D',2.6)}</div>
  <div class="g" style="font-size:20px;font-weight:700;margin-top:14px">Lunas</div>
  {amt('78.540',48,'#fff')}
  <div style="margin-top:12px;background:rgba(0,0,0,.16);border-radius:12px;padding:10px 14px;display:flex;gap:10px;align-items:center;font-size:14px">{ic('sound',18,'#fff')} “Pembayaran diterima, tujuh puluh delapan ribu lima ratus empat puluh rupiah”</div>
 </div></div>
<div class="body" style="padding-top:16px">
 <div class="card" style="padding:4px 16px">
  <div class="row" style="padding:12px 0"><div class="grow m">Dibayar dari</div><div class="n">QRIS · DANA</div></div>
  <div class="row" style="padding:12px 0"><div class="grow m">Pesanan</div><div class="n">A-0142 · Meja 4</div></div>
  <div class="row" style="padding:12px 0"><div class="grow m">Struk</div><div class="n" style="display:flex;gap:6px;align-items:center;color:var(--paid)">{ic('printer',18,'#15803D')} Tercetak</div></div>
 </div>
 <div style="display:flex;gap:8px;margin-top:12px"><div class="input grow">WhatsApp 08xx</div><div class="btn ink sm" style="height:50px">Kirim</div></div>
</div>
<div style="padding:16px;display:flex;gap:10px"><div class="btn" style="flex:1">{ic('printer',20)} Cetak</div><div class="btn p" style="flex:1.6">Pesanan baru</div></div>''')

# ---------------- Pesanan / meja ----------------
TABLES = [('1','Kosong','',''),('2','Terisi','Rp 56.000','32 mnt'),('3','Kosong','',''),('4','Terisi','Rp 82.000','18 mnt'),('5','QR','Rp 41.000','baru'),('6','Kosong','',''),('Teras 1','Terisi','Rp 24.000','6 mnt'),('Teras 2','Kosong','','')]
def table_cards(cols=2):
    out=''
    for n,st,a,t in TABLES:
        if st=='Kosong': out+=f'<div class="card" style="padding:14px;height:92px;background:transparent;border-style:dashed"><div class="g" style="font-weight:700;font-size:17px;color:var(--ink3)">Meja {n}</div><div style="font-size:13px;color:var(--ink3);margin-top:4px">Kosong</div></div>'
        elif st=='QR': out+=f'<div class="card" style="padding:14px;height:92px;border:2px solid var(--accent);background:var(--accent-soft);position:relative"><span class="pill acc" style="position:absolute;top:12px;right:12px;background:#fff">QR · baru</span><div class="g" style="font-weight:700;font-size:17px">Meja {n}</div><div class="tnum" style="font-weight:600;margin-top:4px">{a}</div><div style="font-size:12px;color:var(--accent-deep)">Menunggu diterima</div></div>'
        else: out+=f'<div class="card" style="padding:14px;height:92px"><div class="g" style="font-weight:700;font-size:17px">Meja {n}</div><div class="tnum" style="font-weight:600;margin-top:4px">{a}</div><div style="font-size:12px;color:var(--ink2)">Belum bayar · {t}</div></div>'
    return f'<div style="display:grid;grid-template-columns:repeat({cols},1fr);gap:10px">{out}</div>'
screen('20-pesanan', 'Pesanan & meja', 'Pesanan', STATUS + hdr('Pesanan', '4 meja terisi · Rp 203.000 belum dibayar', '<div class="btn sm">+ Bawa pulang</div>') + f'''
<div class="body">
 <div class="card" style="padding:12px 14px;display:flex;align-items:center;gap:12px;border:2px solid var(--accent);margin-bottom:12px">{ic('qr',24,'#FF6100')}<div class="grow"><div style="font-weight:700">Pesanan baru dari Meja 5</div><div style="font-size:13px;color:var(--ink2)">Dewi · 2 item · Rp 41.000 · bayar di kasir</div></div><div class="btn p sm">Lihat</div></div>
 <div class="chips"><span class="chip on">Meja</span><span class="chip">Bawa pulang · 2</span><span class="chip">Selesai hari ini</span></div>
 {table_cards()}
</div>''' + tabs('pesanan', badge='1'))

screen('21-meja', 'Meja 4 (open bill)', 'Pesanan', STATUS + hdr('Meja 4', 'Dibuka 18 mnt lalu oleh Rina · 3 orang', '<div style="color:var(--ink2)">'+ic('lainnya',24)+'</div>', back=True) + f'''
<div class="body">
 <div class="label" style="margin-top:4px">Pesanan 1 · 10:12 · terkirim ke dapur</div>
 <div class="card" style="padding:0 16px">{bill_lines()}</div>
 <div class="label">Pesanan 2 · 10:25 · tambahan</div>
 <div class="card" style="padding:0 16px"><div style="display:flex;gap:10px;padding:10px 0"><div class="g" style="font-weight:700;width:22px">1×</div><div class="grow"><div style="font-weight:600">Kentang Goreng</div><div style="font-size:13px;color:var(--ink2)">Siap di dapur</div></div><div class="tnum" style="font-weight:600">20.000</div></div></div>
 <div class="card pad" style="margin-top:12px"><div class="kv"><span>Subtotal</span><span>88.000</span></div><div class="kv"><span>Service + PB1</span><span>13.640</span></div><div class="hr"></div><div style="display:flex;justify-content:space-between;align-items:baseline"><b>Total</b>{amt('101.640',28)}</div></div>
</div>
<div style="padding:16px;display:flex;gap:10px"><div class="btn" style="flex:1">{ic('plus',20)} Tambah pesanan</div><div class="btn p" style="flex:1">Bayar</div></div>''')

# ---------------- Shift ----------------
screen('30-shift', 'Shift & kas kecil', 'Shift', STATUS + hdr('Shift', 'Rina · dibuka 07:02', '<div class="av">RW</div>') + f'''
<div class="body">
 <div class="card pad">
  <div style="color:var(--ink2)">Seharusnya ada di laci</div>
  <div style="margin:4px 0 10px">{amt('486.000',36)}</div>
  <div class="kv"><span>Modal awal</span><span>200.000</span></div>
  <div class="kv"><span>Penjualan tunai · 12</span><span>322.000</span></div>
  <div class="kv"><span>Kas masuk</span><span>+ 50.000</span></div>
  <div class="kv"><span>Kas keluar · 2</span><span style="color:var(--problem)">− 86.000</span></div>
 </div>
 <div style="display:flex;gap:10px;margin-top:12px"><div class="btn" style="flex:1;font-size:15px">− Kas keluar</div><div class="btn" style="flex:1;font-size:15px">+ Kas masuk</div></div>
 <div class="label">Kas kecil hari ini</div>
 <div class="card">
  <div class="row"><div class="grow"><div class="n">Es batu 2 karung</div><div class="m">Belanja bahan · 09:15 · Rina · 📎 nota</div></div><div class="tnum n" style="color:var(--problem)">−36.000</div></div>
  <div class="row"><div class="grow"><div class="n">Isi ulang gas</div><div class="m">Operasional · 11:40 · Rina</div></div><div class="tnum n" style="color:var(--problem)">−50.000</div></div>
  <div class="row"><div class="grow"><div class="n">Tukar uang kecil</div><div class="m">Tambah modal · 12:05 · Mira</div></div><div class="tnum n" style="color:var(--paid)">+50.000</div></div>
 </div>
</div>
<div style="padding:12px 16px"><div class="btn ink">Tutup shift</div></div>''' + tabs('shift'))

screen('31-kas-keluar', 'Kas keluar', 'Shift', STATUS + hdr('Shift', 'Rina') + '<div class="body"></div>' + tabs('shift') + f'''
<div class="scrim"></div>
<div class="sheet"><div class="grab"></div>
 <div class="g" style="font-size:18px;font-weight:700">Kas keluar dari laci</div>
 <div style="margin:8px 0 12px">{amt('36.000',40)}</div>
 <div class="label" style="margin-left:0;margin-top:4px">Untuk</div>
 <div style="display:flex;gap:8px;flex-wrap:wrap"><span class="chip on">Belanja bahan</span><span class="chip">Operasional</span><span class="chip">Setor ke pemilik</span><span class="chip">Lainnya</span></div>
 <div class="input" style="margin-top:12px;color:var(--ink)">Es batu 2 karung</div>
 <div class="card" style="margin-top:10px;padding:12px 14px;display:flex;gap:10px;align-items:center;border-style:dashed">{ic('camera',22,'#57534E')}<div class="grow" style="color:var(--ink2)">Foto nota (opsional)</div></div>
 <div class="keys" style="margin-top:12px">{''.join(f'<div style="height:50px;font-size:22px">{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','000','0','⌫'])}</div>
 <div class="btn p" style="margin-top:12px">Simpan kas keluar</div>
</div>''')

screen('32-tutup-shift', 'Tutup shift', 'Shift', STATUS + hdr('Tutup shift', 'Rina · 07:02 – 15:04', back=True) + f'''
<div class="body">
 <div class="card pad">
  <div class="kv"><span>Modal awal</span><span>200.000</span></div><div class="kv"><span>Penjualan tunai</span><span>322.000</span></div><div class="kv"><span>Kas masuk / keluar</span><span>− 36.000</span></div><div class="hr"></div>
  <div class="kv" style="font-weight:700"><span style="color:var(--ink)">Seharusnya ada</span><span>486.000</span></div>
 </div>
 <div class="label">Uang yang dihitung</div>
 <div class="card pad" style="border:2px solid var(--ink)">{amt('476.000',30)}</div>
 <div class="card pad" style="margin-top:10px;background:var(--problem-soft);border-color:#F5C2BC">
  <div style="display:flex;justify-content:space-between;color:var(--problem);font-weight:700"><span>Selisih</span><span class="tnum">−Rp 10.000</span></div>
  <div style="display:flex;gap:8px;margin-top:10px;flex-wrap:wrap"><span class="chip on">Kembalian salah</span><span class="chip">Belum dicatat</span><span class="chip">Lainnya</span></div>
 </div>
 <div class="label">QRIS & pesanan</div>
 <div class="card"><div class="row"><div class="grow n">QRIS lunas · 31</div><div class="tnum n">962.000</div></div><div class="row"><div class="grow"><div class="n">Meja belum bayar</div><div class="m">Dipindah ke shift berikutnya</div></div><span class="pill wait">2 meja</span></div></div>
</div>
<div style="padding:16px"><div class="btn p">Tutup shift & kirim laporan</div></div>''')

# ---------------- Ringkasan / Lainnya ----------------
BARS = [3,5,6,5,8,12,10,7,6,6,8,9,7,4]
screen('40-ringkasan', 'Ringkasan (pemilik)', 'Pemilik', STATUS + hdr('Ringkasan', 'Hari ini · semua outlet', '<span class="chip" style="color:var(--ink)">Hari ini ▾</span>') + f'''
<div class="body">
 <div class="card pad">
  <div style="color:var(--ink2)">Penjualan</div>
  <div style="display:flex;align-items:baseline;gap:10px">{amt('4.812.000',34)}<span style="color:var(--paid);font-weight:700;font-size:14px">↑ 12%</span></div>
  <div style="display:flex;height:8px;border-radius:4px;overflow:hidden;margin:12px 0 8px"><div style="flex:74;background:var(--ink)"></div><div style="flex:24;background:var(--accent)"></div><div style="flex:2;background:var(--ink3)"></div></div>
  <div style="display:flex;justify-content:space-between;font-size:13px;color:var(--ink2)"><span>■ QRIS 3,56 jt</span><span style="color:var(--accent-deep)">■ Tunai 1,25 jt</span><span>Kas keluar 86rb</span></div>
  <div style="display:flex;align-items:flex-end;gap:4px;height:64px;margin-top:14px">{''.join(f'<div style="flex:1;height:{b*8}%;background:{"var(--accent)" if b==12 else "var(--s2)"};border-radius:3px 3px 0 0"></div>' for b in BARS)}</div>
 </div>
 <div class="card" style="margin-top:12px;padding:12px 14px;display:flex;gap:10px;align-items:center;background:var(--problem-soft);border-color:#F5C2BC">{ic('sound',22,'#B42318')}<div class="grow" style="color:var(--problem);font-size:14px"><b>HP Kemang senyap</b> 18 mnt. 2 pembayaran mungkin tidak terdengar.</div></div>
 <div class="label">Outlet</div>
 <div class="card">
  <div class="row"><span class="dot" style="color:var(--paid)"></span><div class="grow"><div class="n">Tebet</div><div class="m">58 trx · 2 meja terbuka</div></div><div class="r"><div class="tnum n">2.104.000</div><div class="m" style="color:var(--problem)">selisih −10rb</div></div></div>
  <div class="row"><span class="dot" style="color:var(--problem)"></span><div class="grow"><div class="n">Kemang</div><div class="m">41 trx · HP senyap</div></div><div class="r"><div class="tnum n">1.612.000</div><div class="m">shift Budi</div></div></div>
  <div class="row"><span class="dot" style="color:var(--paid)"></span><div class="grow"><div class="n">Cikini</div><div class="m">33 trx</div></div><div class="r"><div class="tnum n">1.096.000</div><div class="m">shift Ayu</div></div></div>
 </div>
</div>''' + tabs('ringkasan'))

screen('41-lainnya', 'Lainnya', 'Pemilik', STATUS + hdr('Lainnya', 'Kopi Senja · Tebet · HP kasir 1') + f'''
<div class="body">
 <div class="card" style="padding:14px 16px;display:flex;align-items:center;gap:12px"><div class="av" style="width:44px;height:44px">SW</div><div class="grow"><div class="n" style="font-weight:700">Sari Wulandari</div><div style="font-size:13px;color:var(--ink2)">Pemilik</div></div><div class="btn sm">Ganti kasir</div></div>
 <div class="label">HP ini</div>
 <div class="card">
  <div class="row">{ic('phone',22,'#57534E')}<div class="grow"><div class="n">Cek perangkat</div><div class="m">Suara, baterai, notifikasi</div></div><span class="pill wait">1 perlu diperbaiki</span></div>
  <div class="row">{ic('printer',22,'#57534E')}<div class="grow"><div class="n">Printer</div><div class="m">RPP02N · 58 mm · cetak otomatis</div></div>{ic('chev',20,'#A8A29E')}</div>
  <div class="row">{ic('lock',22,'#57534E')}<div class="grow"><div class="n">Kunci otomatis</div><div class="m">Minta PIN setelah 15 menit diam</div></div>{ic('chev',20,'#A8A29E')}</div>
 </div>
 <div class="label">Usaha</div>
 <div class="card">
  <div class="row">{ic('users',22,'#57534E')}<div class="grow"><div class="n">Tim</div><div class="m">5 orang · kasir, manajer</div></div>{ic('chev',20,'#A8A29E')}</div>
  <div class="row">{ic('pesanan',22,'#57534E')}<div class="grow"><div class="n">Menu</div><div class="m">24 item · 4 kategori</div></div>{ic('chev',20,'#A8A29E')}</div>
  <div class="row">{ic('meja',22,'#57534E')}<div class="grow"><div class="n">Meja & QR meja</div><div class="m">10 meja · cetak QR</div></div>{ic('chev',20,'#A8A29E')}</div>
  <div class="row">{ic('qr',22,'#57534E')}<div class="grow"><div class="n">QRIS</div><div class="m">Aktif · 2 stiker</div></div><span class="pill paid">Aktif</span></div>
  <div class="row">{ic('store',22,'#57534E')}<div class="grow"><div class="n">Outlet & paket</div><div class="m">Pro · uji coba sampai 18 Jan</div></div>{ic('chev',20,'#A8A29E')}</div>
 </div>
</div>''' + tabs('lainnya'))

# ---------------- Customer web (table QR) ----------------
screen('50-web-menu', 'Menu meja (pelanggan)', 'Pelanggan', STATUS + f'''
<div style="padding:12px 16px"><div style="display:flex;align-items:center;gap:10px"><div class="logo" style="width:40px;height:40px;font-size:16px;margin:0">KS</div><div class="grow"><div class="g" style="font-size:20px;font-weight:800">Kopi Senja</div><div style="font-size:13px;color:var(--ink2)">Tebet · <b style="color:var(--ink)">Meja 5</b></div></div></div></div>
<div class="body">{CHIPS.replace('Favorit','Terlaris')}
 <div class="card">{''.join(f'<div class="row" style="padding:12px 14px"><div style="width:64px;height:64px;border-radius:12px;background:var(--s2);flex:none"></div><div class="grow"><div class="n">{n}</div><div class="m">{d}</div><div class="tnum" style="font-weight:600;margin-top:4px">Rp {p}</div></div><div class="btn sm" style="width:40px;padding:0;{"background:var(--accent);color:#fff;border-color:var(--accent)" if q else ""}">{q or "+"}</div></div>' for n,d,p,q in [('Kopi Susu Senja','Espresso, susu, gula aren','22.000','2'),('Americano','Espresso dan air','20.000',''),('Croissant','Butter, dipanggang tiap pagi','24.000',''),('Matcha Latte','Habis hari ini','28.000','')])}</div>
</div>
<div class="cartbar" style="bottom:20px;background:var(--accent)"><div class="grow"><div style="font-size:12px;color:#ffe4d1">2 item</div><div class="amt" style="font-size:22px;color:#fff"><span class="rp" style="color:#ffe4d1">Rp</span>44.000</div></div><div style="font-weight:700">Pesan →</div></div>''')

screen('51-web-status', 'Status pesanan (pelanggan)', 'Pelanggan', STATUS + f'''
<div style="padding:20px 20px 8px"><div style="font-size:13px;color:var(--ink2)">Kopi Senja · Tebet · Meja 5</div><div class="g" style="font-size:26px;font-weight:800;margin-top:4px">Pesanan diterima</div><div style="color:var(--ink2)">No. A-0151 · Dewi</div></div>
<div class="body">
 <div class="card pad">
  {''.join(f'<div style="display:flex;gap:12px;align-items:flex-start;padding:6px 0"><div style="width:24px;height:24px;border-radius:50%;flex:none;background:{bg};display:flex;align-items:center;justify-content:center">{mark}</div><div><div style="font-weight:600;color:{col}">{t}</div><div style="font-size:13px;color:var(--ink2)">{s}</div></div></div>' for t,s,bg,mark,col in [('Diterima kasir','10:31','var(--paid)',ic('check',14,'#fff',3),'var(--ink)'),('Dimasak','Perkiraan 8 menit','var(--accent)','','var(--ink)'),('Siap diantar','','var(--s2)','','var(--ink3)')])}
 </div>
 <div class="card" style="padding:4px 16px;margin-top:12px"><div style="display:flex;gap:10px;padding:10px 0"><div class="g" style="font-weight:700;width:22px">2×</div><div class="grow"><div style="font-weight:600">Kopi Susu Senja</div><div style="font-size:13px;color:var(--ink2)">Es · Less sugar</div></div><div class="tnum" style="font-weight:600">44.000</div></div></div>
 <div class="card pad" style="margin-top:12px;display:flex;justify-content:space-between;align-items:center"><div><div style="font-weight:700">Bayar di kasir</div><div style="font-size:13px;color:var(--ink2)">Atau bayar sekarang dengan QRIS</div></div><div class="btn p sm">Bayar QRIS</div></div>
</div>
<div style="padding:16px"><div class="btn">+ Pesan lagi</div></div>''')

# ---------------- Tablet landscape ----------------
def rail(on, badge=None):
    items=[('kasir','Kasir'),('pesanan','Pesanan'),('shift','Shift'),('ringkasan','Ringkasan'),('lainnya','Lainnya')]
    out='<div class="logo" style="margin-bottom:10px">B</div>'
    for k,l in items:
        b=f'<span class="badge" style="right:-12px">{badge}</span>' if badge and k=="pesanan" else ''
        out+=f'<div class="{"on" if k==on else ""}"><span style="position:relative">{ic(k)}{b}</span>{l}</div>'
    out+='<div style="flex:1"></div><div class="av" style="width:44px;height:44px">RW</div>'
    return f'<div class="rail">{out}</div>'
def bill_panel(title, sub, lines_html, total, cta, extra=''):
    return f'''<div style="width:400px;background:var(--surface);border-left:1px solid var(--line);display:flex;flex-direction:column">
 <div style="padding:20px 22px 12px;display:flex;align-items:center;gap:10px"><div class="grow"><div class="g" style="font-size:20px;font-weight:700">{title}</div><div style="font-size:13px;color:var(--ink2)">{sub}</div></div><span class="chip" style="color:var(--ink)">Meja 4</span></div>
 <div style="padding:0 22px"><div class="seg"><div class="on">Makan di sini</div><div>Bawa pulang</div></div></div>
 <div style="padding:6px 22px;flex:1;overflow:hidden">{lines_html}{extra}</div>
 <div style="padding:14px 22px;border-top:1px solid var(--line)">{TOT}<div class="hr"></div><div style="display:flex;justify-content:space-between;align-items:baseline"><b>Total</b>{amt(total,32)}</div>
 <div style="display:flex;gap:10px;margin-top:14px">{cta}</div></div></div>'''

screen('60-tablet-pro', 'Tablet: Kasir Pro', 'Tablet', rail('kasir', '1') + f'''
<div style="flex:1;display:flex;flex-direction:column;padding:20px 24px 0;min-width:0">
 <div style="display:flex;align-items:center;gap:12px;margin-bottom:14px"><div class="grow"><div class="g" style="font-size:22px;font-weight:700">Kopi Senja · Tebet</div><div style="font-size:13px;color:var(--ink2)">Rina · shift 07:02</div></div><div class="input" style="width:280px;padding:10px 14px;display:flex;gap:8px;align-items:center">{ic('search',18,'#A8A29E')} Cari menu</div>{SOUND}</div>
 <div style="display:flex;gap:12px;align-items:center"><div style="width:280px">{MODE('menu').replace('margin-bottom:12px','margin-bottom:0')}</div><div class="grow">{CHIPS.replace('padding:2px 0 12px','padding:2px 0 0')}</div></div><div style="height:14px"></div>
 {tiles(4)}
</div>''' + bill_panel('Pesanan baru', 'A-0142 · Rina', bill_lines(), '78.540', '<div class="btn" style="flex:1">Simpan ke meja</div><div class="btn p" style="flex:1.3">Bayar</div>', '<div style="padding:12px 0;border-top:1px solid var(--line);color:var(--accent-deep);font-weight:600">Tambah diskon · catatan</div>'), 'tablet')

screen('61-tablet-meja', 'Tablet: Pesanan & meja', 'Tablet', rail('pesanan', '1') + f'''
<div style="flex:1;display:flex;flex-direction:column;padding:20px 24px 0;min-width:0">
 <div style="display:flex;align-items:center;gap:12px;margin-bottom:14px"><div class="grow"><div class="g" style="font-size:22px;font-weight:700">Pesanan</div><div style="font-size:13px;color:var(--ink2)">4 meja terisi · Rp 203.000 belum dibayar</div></div><div class="btn sm">+ Bawa pulang</div></div>
 <div class="card" style="padding:12px 14px;display:flex;align-items:center;gap:12px;border:2px solid var(--accent);margin-bottom:14px">{ic('qr',24,'#FF6100')}<div class="grow"><b>Pesanan baru dari Meja 5</b> · Dewi · 2 item · Rp 41.000 · bayar di kasir</div><div class="btn sm">Tolak</div><div class="btn p sm">Terima & kirim ke dapur</div></div>
 {table_cards(4)}
</div>''' + bill_panel('Meja 4', 'Dibuka 18 mnt · 2 pesanan', '<div class="label" style="margin-left:0">Pesanan 1 · 10:12 · di dapur</div>' + bill_lines() + '<div class="label" style="margin-left:0">Pesanan 2 · 10:25</div><div style="display:flex;gap:10px;padding:10px 0;border-top:1px solid var(--line)"><div class="g" style="font-weight:700;width:22px">1×</div><div class="grow" style="font-weight:600">Kentang Goreng</div><div class="tnum" style="font-weight:600">20.000</div></div>', '101.640', '<div class="btn" style="flex:1">+ Tambah</div><div class="btn" style="flex:.8">Split</div><div class="btn p" style="flex:1.2">Bayar</div>'), 'tablet')

screen('62-tablet-bayar', 'Tablet: Bayar tunai', 'Tablet', rail('kasir') + f'''
<div style="flex:1;display:flex;align-items:center;justify-content:center;padding:24px">
 <div class="card" style="width:560px;padding:24px">
  <div style="display:flex;justify-content:space-between"><div style="color:var(--ink2)">Total bayar · A-0142 · Meja 4</div><span style="color:var(--accent-deep);font-weight:600">Ubah pesanan</span></div>
  <div style="margin:4px 0 14px">{amt('78.540',48)}</div>
  <div class="seg"><div>QRIS</div><div class="on">Tunai</div><div>Split</div></div>
  <div style="display:flex;justify-content:space-between;align-items:baseline;margin-top:18px"><span style="color:var(--ink2)">Uang diterima</span>{amt('100.000',34)}</div>
  <div style="text-align:right;color:var(--paid);font-weight:700;font-size:18px;margin-top:2px">Kembalian Rp 21.460</div>
  <div style="display:flex;gap:8px;margin:14px 0"><span class="chip">Uang pas</span><span class="chip">80.000</span><span class="chip on">100.000</span><span class="chip">150.000</span></div>
  <div class="keys">{''.join(f'<div style="height:58px">{k}</div>' for k in ['1','2','3','4','5','6','7','8','9','000','0','⌫'])}</div>
  <div class="btn p" style="margin-top:14px">Terima tunai</div>
 </div>
</div>''' + bill_panel('Pesanan baru', 'A-0142 · Rina', bill_lines(), '78.540', '<div class="btn" style="flex:1;opacity:.5">Simpan ke meja</div>'), 'tablet')

# ---------------- Overview board ----------------
groups = []
for g in ['Mulai','Kasir','Pesanan','Shift','Pemilik','Pelanggan','Tablet']:
    items = [s for s in SCREENS if s[2] == g]
    cards = ''.join(f'<figure><img src="png/{n}.png" style="width:{300 if k=="phone" else 760}px"><figcaption>{t}</figcaption></figure>' for n,t,_,k in items)
    groups.append(f'<section><h2>{g}</h2><div class="strip">{cards}</div></section>')
(OUT/'index.html').write_text('''<!DOCTYPE html><html lang="id"><head><meta charset="utf-8"><title>BarraPOS v2 mockups</title><meta name="claude:search" content="A board of mobile and tablet app mockups for a point-of-sale and QRIS soundbox app, grouped by journey: sign-up, cashier PIN, menu and cart, payment, open bills per table, petty cash, shift close, owner summary and a customer table menu. Warm paper background, ink text and one orange accent."><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="tokens.css"><style>
body{background:var(--paper);padding:40px 24px}@media(max-width:700px){figure img{max-width:100%;height:auto}}h1{font-family:"Schibsted Grotesk";font-size:34px;letter-spacing:-.5px}p.lead{color:var(--ink2);max-width:760px;margin:6px 0 24px}
section{margin:28px 0}h2{font-family:"Schibsted Grotesk";font-size:20px;margin-bottom:12px}.strip{display:flex;gap:22px;flex-wrap:wrap;align-items:flex-start}
figure img{border-radius:22px;box-shadow:0 10px 30px rgba(23,24,28,.14);display:block}figcaption{font-size:13px;color:var(--ink2);margin-top:8px}</style></head><body>
<h1>BarraPOS v2 · journeys & design</h1><p class="lead">Warm paper, ink and one orange accent (Barraprima brand). Phone portrait for every role, tablet landscape for Pro. PIN switching, open bills per table, tagih cepat, kas kecil, pesanan QR meja, Ringkasan for owners.</p>'''+''.join(groups)+'</body></html>')
print(len(SCREENS), 'screens')
