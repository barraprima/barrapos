"use client";

import { useEffect, useMemo, useState } from "react";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { api, type Entry, type Staff } from "@/lib/api";
import { dayLabel, hm, issuerLabel, methodLabel, rupiah, today } from "@/lib/format";
import { useGuard } from "@/lib/session";

export default function TransactionsPage() {
  const s = useGuard();
  const [from, setFrom] = useState(today(-6));
  const [to, setTo] = useState(today());
  const [outlet, setOutlet] = useState("");
  const [method, setMethod] = useState("");
  const [q, setQ] = useState("");
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [staff, setStaff] = useState<Staff[]>([]);

  useEffect(() => {
    if (!s.base) return;
    setEntries(null);
    const p = new URLSearchParams({ from, to, limit: "500" });
    if (outlet) p.set("outlet_id", outlet);
    if (method) p.set("method", method);
    api<{ transactions: Entry[] }>("GET", `${s.base}/transactions?${p}`).then((r) => setEntries(r.transactions ?? []));
    api<{ staff: Staff[] }>("GET", `${s.base}/staff`).then((r) => setStaff(r.staff ?? []), () => {});
  }, [s.base, from, to, outlet, method]);

  const shown = useMemo(() => {
    const term = q.trim().toLowerCase();
    if (!entries) return [];
    if (!term) return entries;
    return entries.filter(
      (e) =>
        String(e.amount).includes(term.replace(/\D/g, "") || "x") ||
        (e.note ?? "").toLowerCase().includes(term) ||
        (e.payment_id ?? "").toLowerCase().includes(term),
    );
  }, [entries, q]);

  if (s.loading || !s.business) return <Spinner />;
  const outletName = (id?: string) => (id ? s.outlets.find((o) => o.id === id)?.name ?? "?" : "Tingkat usaha");
  const staffName = (id?: string) => staff.find((x) => x.id === id)?.name;

  const days = new Map<string, Entry[]>();
  for (const e of shown) days.set(e.business_day, [...(days.get(e.business_day) ?? []), e]);

  const csv = () => {
    const head = "waktu,hari_usaha,outlet,metode,nominal,penerbit,kasir,catatan,id_pembayaran\n";
    const lines = shown.map((e) =>
      [e.occurred_at, e.business_day, outletName(e.outlet_id), methodLabel(e.method), e.amount, e.issuer ?? "",
        staffName(e.member_id) ?? "", (e.note ?? "").replace(/[",\n]/g, " "), e.payment_id ?? ""].join(","),
    );
    const url = URL.createObjectURL(new Blob([head + lines.join("\n")], { type: "text/csv" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `transaksi-${from}-${to}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <>
      <TopBar
        title="Transaksi"
        action={
          <button className="btn sm" onClick={csv} disabled={!shown.length}>
            Ekspor CSV
          </button>
        }
      />
      <main className="page">
        <input placeholder="Cari nominal, catatan, no. referensi" value={q} onChange={(e) => setQ(e.target.value)} style={{ marginBottom: 12 }} />
        <div className="grid2" style={{ marginBottom: 12 }}>
          <input type="date" value={from} max={to} onChange={(e) => setFrom(e.target.value)} />
          <input type="date" value={to} min={from} max={today()} onChange={(e) => setTo(e.target.value)} />
        </div>
        <div className="chips">
          <select value={outlet} onChange={(e) => setOutlet(e.target.value)} style={{ width: "auto" }}>
            <option value="">Semua outlet</option>
            {s.outlets.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          {[
            ["", "Semua"],
            ["qris_dynamic", "QRIS dinamis"],
            ["qris_static", "QRIS stiker"],
            ["cash", "Tunai"],
          ].map(([k, label]) => (
            <button key={k} className={`chip ${method === k ? "on" : ""}`} onClick={() => setMethod(k)}>
              {label}
            </button>
          ))}
        </div>
        {entries === null ? (
          <Spinner />
        ) : shown.length === 0 ? (
          <p className="muted" style={{ textAlign: "center", marginTop: 40 }}>
            Tidak ada transaksi.
          </p>
        ) : (
          Array.from(days.entries()).map(([day, list]) => (
            <div className="card flush" key={day}>
              <div className="row" style={{ background: "var(--bg)", borderRadius: "16px 16px 0 0" }}>
                <b className="grow">{dayLabel(day)}</b>
                <span className="muted small">
                  {list.length} transaksi · {rupiah(list.reduce((a, e) => a + e.amount, 0))}
                </span>
              </div>
              {list.map((e) => (
                <div className="row" key={e.id}>
                  <div className="grow">
                    <div className="t">{e.note || methodLabel(e.method)}</div>
                    <div className="s">
                      {hm(e.occurred_at)} · {outletName(e.outlet_id)}
                      {staffName(e.member_id) ? ` · ${staffName(e.member_id)}` : ""}
                      {e.method !== "cash" ? ` · ${issuerLabel(e.issuer)}` : " · tunai"}
                    </div>
                  </div>
                  <div className="right">
                    <div className="t">{rupiah(e.amount)}</div>
                    <div className="s">{methodLabel(e.method)}</div>
                  </div>
                </div>
              ))}
            </div>
          ))
        )}
      </main>
      <Tabs />
    </>
  );
}
