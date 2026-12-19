"use client";

import Link from "next/link";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { isAdmin, useGuard } from "@/lib/session";

const items = [
  { href: "/manage/team/", title: "Tim", sub: "Kasir dan manajer: email, password, peran, outlet", admin: false },
  { href: "/manage/qris/", title: "QRIS", sub: "Status QRIS dan QRIS stiker per outlet", admin: false },
  { href: "/manage/menu/", title: "Menu (Pro)", sub: "Item, harga per outlet, varian, tambahan, stok", admin: false },
  { href: "/manage/outlet/", title: "Outlet", sub: "Pro, service charge, PB1, alamat struk", admin: false },
  { href: "/manage/devices/", title: "HP outlet", sub: "HP yang mengumumkan pembayaran", admin: false },
  { href: "/manage/shifts/", title: "Shift & selisih kas", sub: "Riwayat buka dan tutup shift", admin: false },
];

export default function ManagePage() {
  const s = useGuard();
  if (s.loading || !s.business) return <Spinner />;
  return (
    <>
      <TopBar title="Kelola" sub={s.business.name} />
      <main className="page">
        <div className="alert info">
          <b>Langkah awal:</b> 1) tambahkan kasir di <i>Tim</i>, 2) kasir masuk di aplikasi BarraPOS di HP outlet dengan
          email dan password-nya, lalu buka shift. QRIS diaktifkan oleh tim BarraPOS (lihat <i>QRIS</i>). Anda juga bisa
          masuk di aplikasi dengan akun ini.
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
