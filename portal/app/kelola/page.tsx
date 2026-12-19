"use client";

import Link from "next/link";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { isAdmin, useGuard } from "@/lib/session";

const items = [
  { href: "/kelola/tim/", title: "Tim", sub: "Kasir dan manajer: email, password, peran, outlet", admin: false },
  { href: "/kelola/pembayaran/", title: "Pembayaran QRIS", sub: "Hubungkan akun Midtrans dan QRIS stiker", admin: true },
  { href: "/kelola/outlet/", title: "Outlet", sub: "Tambah outlet, jam tutup buku", admin: true },
  { href: "/kelola/perangkat/", title: "HP outlet", sub: "HP yang mengumumkan pembayaran", admin: false },
  { href: "/kelola/shift/", title: "Shift & selisih kas", sub: "Riwayat buka dan tutup shift", admin: false },
];

export default function KelolaPage() {
  const s = useGuard();
  if (s.loading || !s.business) return <Spinner />;
  return (
    <>
      <TopBar title="Kelola" sub={s.business.name} />
      <main className="page">
        <div className="alert info">
          <b>Langkah awal:</b> 1) hubungkan akun Midtrans di <i>Pembayaran QRIS</i>, 2) tambahkan kasir di <i>Tim</i>, 3) kasir
          masuk di aplikasi BarraPOS di HP outlet dengan email dan password-nya. Anda juga bisa masuk di aplikasi dengan
          akun ini.
        </div>
        <div className="card flush">
          {items
            .filter((i) => !i.admin || isAdmin(s.role))
            .map((i) => (
              <Link href={i.href} className="row" key={i.href} style={{ color: "inherit" }}>
                <div className="grow">
                  <div className="t">{i.title}</div>
                  <div className="s">{i.sub}</div>
                </div>
                <span className="muted">›</span>
              </Link>
            ))}
        </div>
      </main>
      <Tabs />
    </>
  );
}
