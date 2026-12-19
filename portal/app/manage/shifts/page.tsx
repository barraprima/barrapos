"use client";

import { useEffect, useState } from "react";

import { Spinner, Tabs, TopBar } from "@/components/ui";
import { api, type Shift } from "@/lib/api";
import { rupiah, shortDate, hm } from "@/lib/format";
import { useGuard } from "@/lib/session";

export default function ShiftsPage() {
  const s = useGuard();
  const [shifts, setShifts] = useState<Shift[] | null>(null);
  useEffect(() => {
    if (!s.base) return;
    api<{ shifts: Shift[] }>("GET", `${s.base}/shifts?limit=100`).then((r) => setShifts(r.shifts ?? []));
  }, [s.base]);
  if (s.loading || !s.business || shifts === null) return <Spinner />;
  const outletName = (id: string) => s.outlets.find((o) => o.id === id)?.name ?? "?";

  return (
    <>
      <TopBar title="Shift & selisih kas" sub="100 shift terakhir" />
      <main className="page">
        {shifts.length === 0 ? (
          <p className="muted" style={{ textAlign: "center", marginTop: 40 }}>
            Belum ada shift.
          </p>
        ) : (
          <div className="card flush">
            {shifts.map((x) => (
              <div className="row" key={x.id}>
                <div className="grow">
                  <div className="t">
                    {x.member_name} · {outletName(x.outlet_id)}
                  </div>
                  <div className="s">
                    {shortDate(x.opened_at)} – {x.closed_at ? hm(x.closed_at) : "berjalan"} · modal {rupiah(x.opening_cash)} ·
                    tunai {rupiah(x.cash_sales)}
                  </div>
                  {x.variance_reason && <div className="s">Alasan: {x.variance_reason}</div>}
                </div>
                <div className="right">
                  {!x.closed_at ? (
                    <span className="badge ok">berjalan</span>
                  ) : x.variance ? (
                    <span className="badge bad">{rupiah(x.variance)}</span>
                  ) : (
                    <span className="badge off">pas</span>
                  )}
                  {x.closed_at && <div className="s">dihitung {rupiah(x.counted_cash ?? 0)}</div>}
                </div>
              </div>
            ))}
          </div>
        )}
      </main>
      <Tabs />
    </>
  );
}
