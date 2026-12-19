"use client";

import { useState, type FormEvent } from "react";

import { Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly } from "@/lib/api";
import { useGuard } from "@/lib/session";

const TZ: Record<string, string> = { "Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT" };

export default function OutletPage() {
  const s = useGuard();
  const [form, setForm] = useState<{ name: string; time_zone: string; business_day_cutoff: string; settlement_mode: string } | null>(null);
  const { busy, error, run } = useAction();
  if (s.loading || !s.business) return <Spinner />;

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!form) return;
    run(async () => {
      await api("POST", `${s.base}/outlets`, form);
      setForm(null);
      await s.reloadOutlets();
    }, friendly);
  };

  return (
    <>
      <TopBar
        title="Outlet"
        sub={s.business.name}
        action={
          <button className="btn primary sm" onClick={() => setForm({ name: "", time_zone: "Asia/Jakarta", business_day_cutoff: "00:00", settlement_mode: "central" })}>
            + Outlet
          </button>
        }
      />
      <main className="page">
        <div className="card flush">
          {s.outlets.map((o) => (
            <div className="row" key={o.id}>
              <div className="grow">
                <div className="t">{o.name}</div>
                <div className="s">
                  {TZ[o.time_zone] ?? o.time_zone} · tutup buku {o.business_day_cutoff} ·{" "}
                  {o.settlement_mode === "central" ? "rekening pusat" : "rekening sendiri"}
                </div>
              </div>
            </div>
          ))}
        </div>
        <p className="muted small">
          Tutup buku: jam pergantian hari usaha. Contoh 04:00 berarti penjualan jam 01:00 masuk ke hari sebelumnya (untuk outlet
          yang buka sampai larut).
        </p>
      </main>
      {form && (
        <Sheet title="Outlet baru" onClose={() => setForm(null)}>
          <form onSubmit={save}>
            <label className="field">
              <span>Nama outlet</span>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
            </label>
            <div className="grid2">
              <label className="field">
                <span>Zona waktu</span>
                <select value={form.time_zone} onChange={(e) => setForm({ ...form, time_zone: e.target.value })}>
                  <option value="Asia/Jakarta">WIB</option>
                  <option value="Asia/Makassar">WITA</option>
                  <option value="Asia/Jayapura">WIT</option>
                </select>
              </label>
              <label className="field">
                <span>Tutup buku</span>
                <input type="time" value={form.business_day_cutoff} onChange={(e) => setForm({ ...form, business_day_cutoff: e.target.value })} />
              </label>
            </div>
            <label className="field">
              <span>Uang QRIS masuk ke</span>
              <select value={form.settlement_mode} onChange={(e) => setForm({ ...form, settlement_mode: e.target.value })}>
                <option value="central">Rekening pusat usaha (akun Midtrans yang sama)</option>
                <option value="own_account">Rekening sendiri (akun Midtrans outlet ini)</option>
              </select>
            </label>
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setForm(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                Simpan
              </button>
            </div>
          </form>
        </Sheet>
      )}
      <Tabs />
    </>
  );
}
