"use client";

import { useState, type FormEvent } from "react";

import { Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type Outlet } from "@/lib/api";
import { shortDate } from "@/lib/format";
import { isAdmin, useGuard } from "@/lib/session";

const TZ: Record<string, string> = { "Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT" };

type NewForm = { name: string; time_zone: string; business_day_cutoff: string; settlement_mode: string };
type EditForm = { id: string; name: string; address: string; npwpd: string; service: string; pb1: string; cutoff: string };

const pct = (bp: number) => String(bp / 100);
const bp = (v: string) => Math.round(Number(v.replace(",", ".") || 0) * 100);

export default function OutletPage() {
  const s = useGuard();
  const [form, setForm] = useState<NewForm | null>(null);
  const [edit, setEdit] = useState<EditForm | null>(null);
  const { busy, error, run } = useAction();
  if (s.loading || !s.business) return <Spinner />;
  const admin = isAdmin(s.role);

  const create = (e: FormEvent) => {
    e.preventDefault();
    if (!form) return;
    run(async () => {
      await api("POST", `${s.base}/outlets`, form);
      setForm(null);
      await s.reloadOutlets();
    }, friendly);
  };

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!edit) return;
    run(async () => {
      await api("PATCH", `${s.base}/outlets/${edit.id}`, {
        ...(admin ? { name: edit.name, business_day_cutoff: edit.cutoff } : {}),
        address: edit.address,
        npwpd: edit.npwpd,
        service_rate_bp: bp(edit.service),
        pb1_rate_bp: bp(edit.pb1),
      });
      setEdit(null);
      await s.reloadOutlets();
    }, friendly);
  };

  const trial = (o: Outlet) => {
    if (!confirm(`Aktifkan BarraPOS Pro gratis 30 hari untuk ${o.name}? Menu, pesanan, struk dan printer langsung aktif di aplikasi kasir.`)) return;
    run(async () => {
      await api("POST", `${s.base}/outlets/${o.id}/pro-trial`);
      await s.reloadOutlets();
    }, friendly);
  };

  const open = (o: Outlet) =>
    setEdit({
      id: o.id,
      name: o.name,
      address: o.address,
      npwpd: o.npwpd,
      service: pct(o.service_rate_bp),
      pb1: pct(o.pb1_rate_bp),
      cutoff: o.business_day_cutoff,
    });

  return (
    <>
      <TopBar
        title="Outlet"
        sub={s.business.name}
        action={
          admin && (
            <button className="btn primary sm" onClick={() => setForm({ name: "", time_zone: "Asia/Jakarta", business_day_cutoff: "00:00", settlement_mode: "central" })}>
              + Outlet
            </button>
          )
        }
      />
      <main className="page">
        {error && !form && !edit && <p className="error">{error}</p>}
        <div className="card flush">
          {s.outlets.map((o) => (
            <div className="row" key={o.id}>
              <div className="grow" style={{ cursor: "pointer" }} onClick={() => open(o)}>
                <div className="t">
                  {o.name}{" "}
                  <span className={`badge ${o.pro ? "ok" : "off"}`}>{o.pro ? (o.plan === "pro" ? "Pro" : "Pro (uji coba)") : "Basic"}</span>
                </div>
                <div className="s">
                  {TZ[o.time_zone] ?? o.time_zone} · tutup buku {o.business_day_cutoff} · {o.settlement_mode === "central" ? "rekening pusat" : "rekening sendiri"}
                </div>
                <div className="s">
                  Service {pct(o.service_rate_bp)}% · PB1 {pct(o.pb1_rate_bp)}%
                  {o.plan !== "pro" && o.pro_trial_until && ` · uji coba sampai ${shortDate(o.pro_trial_until)}`}
                </div>
              </div>
              {admin && !o.pro && !o.pro_trial_until && (
                <button className="btn sm primary" onClick={() => trial(o)} disabled={busy}>
                  Coba Pro 30 hari
                </button>
              )}
            </div>
          ))}
        </div>
        <div className="card" style={{ background: "var(--blue-soft)", borderColor: "#bfdbfe" }}>
          <b>BarraPOS Pro</b>
          <p className="muted" style={{ margin: "6px 0 0" }}>
            Menu & keranjang, struk cetak atau WhatsApp, printer Bluetooth, laporan per produk. Rp149.000 / outlet / bulan setelah uji coba,
            atau kembali ke Basic tanpa kehilangan data.
          </p>
        </div>
        <p className="muted small">
          Ketuk outlet untuk mengubah alamat struk, NPWPD, service charge dan PB1. Tutup buku: jam pergantian hari usaha.
        </p>
      </main>

      {edit && (
        <Sheet title="Pengaturan outlet" onClose={() => setEdit(null)}>
          <form onSubmit={save}>
            {admin && (
              <label className="field">
                <span>Nama outlet</span>
                <input value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} required />
              </label>
            )}
            <label className="field">
              <span>Alamat (dicetak di struk)</span>
              <input value={edit.address} onChange={(e) => setEdit({ ...edit, address: e.target.value })} />
            </label>
            <label className="field">
              <span>NPWPD (bila terdaftar pajak restoran)</span>
              <input value={edit.npwpd} onChange={(e) => setEdit({ ...edit, npwpd: e.target.value })} />
            </label>
            <div className="grid2">
              <label className="field">
                <span>Service charge %</span>
                <input inputMode="decimal" value={edit.service} onChange={(e) => setEdit({ ...edit, service: e.target.value })} />
              </label>
              <label className="field">
                <span>PB1 %</span>
                <input inputMode="decimal" value={edit.pb1} onChange={(e) => setEdit({ ...edit, pb1: e.target.value })} />
                <small>0 bila belum wajib pajak.</small>
              </label>
            </div>
            {admin && (
              <label className="field">
                <span>Tutup buku</span>
                <input type="time" value={edit.cutoff} onChange={(e) => setEdit({ ...edit, cutoff: e.target.value })} />
              </label>
            )}
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setEdit(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                Simpan
              </button>
            </div>
          </form>
        </Sheet>
      )}

      {form && (
        <Sheet title="Outlet baru" onClose={() => setForm(null)}>
          <form onSubmit={create}>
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
                <option value="central">Rekening pusat usaha</option>
                <option value="own_account">Rekening sendiri milik outlet ini</option>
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
