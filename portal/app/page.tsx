"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { api, type Device, type Entry, type Shift, type SummaryRow } from "@/lib/api";
import { rupiah, today } from "@/lib/format";
import { useGuard } from "@/lib/session";

const SILENT_AFTER_MS = 10 * 60 * 1000;

/** Ringkasan: today's sales, QRIS vs cash, per hour, per outlet. */
export default function SummaryPage() {
  const s = useGuard();
  const [day, setDay] = useState(today());
  const [rows, setRows] = useState<SummaryRow[] | null>(null);
  const [prev, setPrev] = useState<SummaryRow[]>([]);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [devices, setDevices] = useState<Device[]>([]);
  const [shifts, setShifts] = useState<Shift[]>([]);

  useEffect(() => {
    if (!s.base) return;
    const lastWeek = new Date(new Date(day).getTime() - 7 * 86400000).toISOString().slice(0, 10);
    Promise.all([
      api<{ rows: SummaryRow[] }>("GET", `${s.base}/summary?from=${day}&to=${day}`),
      api<{ rows: SummaryRow[] }>("GET", `${s.base}/summary?from=${lastWeek}&to=${lastWeek}`),
      api<{ transactions: Entry[] }>("GET", `${s.base}/transactions?from=${day}&to=${day}&limit=500`),
      api<{ devices: Device[] }>("GET", `${s.base}/devices`).catch(() => ({ devices: [] })),
      api<{ shifts: Shift[] }>("GET", `${s.base}/shifts?limit=50`).catch(() => ({ shifts: [] })),
    ]).then(([a, b, t, d, sh]) => {
      setRows(a.rows ?? []);
      setPrev(b.rows ?? []);
      setEntries(t.transactions ?? []);
      setDevices((d.devices ?? []).filter((x) => !x.revoked));
      setShifts(sh.shifts ?? []);
    });
  }, [s.base, day]);

  if (s.loading || !s.business || rows === null) return <Spinner />;

  const sum = (rs: SummaryRow[], f: (r: SummaryRow) => boolean = () => true) =>
    rs.filter(f).reduce((a, r) => a + r.gross, 0);
  const total = sum(rows);
  const qris = sum(rows, (r) => r.method !== "cash");
  const cash = total - qris;
  const before = sum(prev);
  const change = before > 0 ? Math.round(((total - before) / before) * 100) : null;

  const hours = Array.from({ length: 24 }, () => 0);
  for (const e of entries) hours[new Date(e.occurred_at).getHours()] += e.amount;
  const firstHour = Math.min(7, ...entries.map((e) => new Date(e.occurred_at).getHours()));
  const shown = hours.slice(firstHour, 23);
  const max = Math.max(1, ...shown);
  const peak = shown.indexOf(max) + firstHour;

  const now = Date.now();
  const silent = devices.filter(
    (d) => d.mode === "cashier" && (!d.last_seen_at || now - new Date(d.last_seen_at).getTime() > SILENT_AFTER_MS),
  );
  const outletName = (id: string) => s.outlets.find((o) => o.id === id)?.name ?? "Tanpa outlet";
  const outletIds = Array.from(new Set([...s.outlets.map((o) => o.id), ...rows.map((r) => r.outlet_id)]));

  return (
    <>
      <TopBar
        title={s.business.name}
        sub={`${s.outlets.length} outlet`}
        action={
          <input type="date" value={day} max={today()} onChange={(e) => setDay(e.target.value)} style={{ width: 160 }} />
        }
      />
      <main className="page">
        {silent.length > 0 && day === today() && (
          <Link href="/manage/devices/" className="alert bad" style={{ display: "block" }}>
            <b>
              {silent.length === 1
                ? `HP ${outletName(silent[0].outlet_id)} senyap`
                : `${silent.length} HP outlet senyap`}
            </b>{" "}
            — tidak terhubung lebih dari 10 menit. Pembayaran bisa tidak terdengar. Lihat perangkat ›
          </Link>
        )}
        <div className="card">
          <div className="label">Penjualan semua outlet</div>
          <div className="big">{rupiah(total)}</div>
          {change !== null && (
            <div className={change >= 0 ? "green" : "red"} style={{ fontWeight: 700 }}>
              {change >= 0 ? "↑" : "↓"} {Math.abs(change)}% vs minggu lalu
            </div>
          )}
          <div className="bar">
            <div style={{ width: `${total ? (qris / total) * 100 : 0}%` }} />
            <div style={{ width: `${total ? (cash / total) * 100 : 0}%` }} />
          </div>
          <div style={{ display: "flex", justifyContent: "space-between" }} className="small muted">
            <span>QRIS {rupiah(qris)}</span>
            <span>Tunai {rupiah(cash)}</span>
          </div>
        </div>

        {entries.length > 0 && (
          <div className="card">
            <div style={{ display: "flex", justifyContent: "space-between" }}>
              <h2>Per jam</h2>
              <span className="muted small">puncak {String(peak).padStart(2, "0")}:00</span>
            </div>
            <div className="hours">
              {shown.map((v, i) => (
                <div
                  key={i}
                  className={i + firstHour === peak ? "peak" : ""}
                  style={{ height: `${(v / max) * 100}%` }}
                  title={`${i + firstHour}:00 ${rupiah(v)}`}
                />
              ))}
            </div>
            <div style={{ display: "flex", justifyContent: "space-between" }} className="small muted">
              <span>{String(firstHour).padStart(2, "0")}</span>
              <span>22</span>
            </div>
          </div>
        )}

        <div className="card flush">
          <div className="row">
            <h2 className="grow">Outlet</h2>
            <span className="muted small">Shift</span>
          </div>
          {outletIds.map((id) => {
            const r = rows.filter((x) => x.outlet_id === id);
            const dev = devices.filter((d) => d.outlet_id === id && d.mode === "cashier");
            const quiet = dev.length > 0 && dev.every((d) => silent.includes(d));
            const open = shifts.find((x) => x.outlet_id === id && !x.closed_at);
            const lastClosed = shifts.find((x) => x.outlet_id === id && x.closed_at);
            return (
              <div className="row" key={id || "biz"}>
                <span className="dot" style={{ background: !dev.length ? "#cbd5e1" : quiet ? "#dc2626" : "#16a34a" }} />
                <div className="grow">
                  <div className="t">{id ? outletName(id) : "QRIS tingkat usaha"}</div>
                  <div className="s">
                    {r.reduce((a, x) => a + x.count, 0)} transaksi ·{" "}
                    {!dev.length ? "belum ada HP" : quiet ? "HP senyap" : "HP aktif"}
                  </div>
                </div>
                <div className="right">
                  <div className="t">{rupiah(sum(r))}</div>
                  <div className="s">
                    {open ? (
                      `${open.member_name} berjalan`
                    ) : lastClosed?.variance ? (
                      <span className="red">selisih {rupiah(lastClosed.variance)}</span>
                    ) : (
                      "—"
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
        {total === 0 && (
          <p className="muted" style={{ textAlign: "center" }}>
            Belum ada transaksi di tanggal ini. Siapkan kasir dan pembayaran di <Link href="/manage/">Kelola</Link>.
          </p>
        )}
      </main>
      <Tabs />
    </>
  );
}
