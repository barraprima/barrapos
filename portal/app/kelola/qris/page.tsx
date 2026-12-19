"use client";

import { useEffect, useState } from "react";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { api } from "@/lib/api";
import { useGuard } from "@/lib/session";

type Sticker = { id: string; label: string; scope: string; outlet_id?: string; announce_outlet_ids: string[] };
type Status = { business_ready: boolean; ready_outlet_ids: string[]; stickers: Sticker[] };

/** QRIS status per outlet. Activation is done by the BarraPOS team. */
export default function QrisPage() {
  const s = useGuard();
  const [st, setSt] = useState<Status | null>(null);
  useEffect(() => {
    if (!s.base) return;
    api<Status>("GET", `${s.base}/qris`).then(setSt);
  }, [s.base]);
  if (s.loading || !s.business || !st) return <Spinner />;

  const ready = (id: string, mode: string) => (mode === "central" ? st.business_ready : st.ready_outlet_ids.includes(id));
  const stickersFor = (id: string) =>
    st.stickers.filter((q) => (q.scope === "outlet" ? q.outlet_id === id : q.announce_outlet_ids.includes(id)));
  const allReady = s.outlets.every((o) => ready(o.id, o.settlement_mode));

  return (
    <>
      <TopBar title="QRIS" sub="Pembayaran masuk langsung ke rekening usaha Anda" />
      <main className="page">
        {!allReady && (
          <div className="alert info">
            QRIS untuk sebagian outlet sedang diaktifkan oleh tim BarraPOS. Kami menghubungi Anda bila ada data yang perlu
            dilengkapi. Sementara itu kasir tetap bisa mencatat penjualan tunai.
          </div>
        )}
        <div className="card flush">
          {s.outlets.map((o) => {
            const ok = ready(o.id, o.settlement_mode);
            const stickers = stickersFor(o.id);
            return (
              <div className="row" key={o.id}>
                <span className="dot" style={{ background: ok ? "#16a34a" : "#f59e0b" }} />
                <div className="grow">
                  <div className="t">{o.name}</div>
                  <div className="s">
                    {ok ? "QRIS di layar kasir aktif" : "QRIS sedang disiapkan"} ·{" "}
                    {stickers.length ? `QRIS stiker: ${stickers.map((q) => q.label).join(", ")}` : "belum ada QRIS stiker"}
                  </div>
                </div>
                <span className={`badge ${ok ? "ok" : "warn"}`}>{ok ? "Aktif" : "Disiapkan"}</span>
              </div>
            );
          })}
        </div>
        <p className="muted small">
          QRIS stiker dicetak dan dikirim oleh tim BarraPOS. Setiap pembayaran ke stiker diumumkan otomatis di HP outlet.
          Butuh stiker tambahan atau outlet baru? Hubungi tim BarraPOS.
        </p>
      </main>
      <Tabs />
    </>
  );
}
