"use client";

import { useCallback, useEffect, useState } from "react";

import { Copy, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type Device } from "@/lib/api";
import { shortDate } from "@/lib/format";
import { useGuard } from "@/lib/session";

const SILENT_AFTER_MS = 10 * 60 * 1000;

function problems(h?: Record<string, unknown>): string[] {
  if (!h) return [];
  const p: string[] = [];
  if (typeof h.volume_pct === "number" && h.volume_pct < 50) p.push(`volume ${h.volume_pct}%`);
  if (h.dnd === true) p.push("Jangan Ganggu aktif");
  if (h.battery_opt_ignored === false) p.push("optimasi baterai aktif");
  if (h.notifications_enabled === false) p.push("notifikasi diblokir");
  if (h.bluetooth_audio === true) p.push("suara ke Bluetooth");
  if (h.tts_indonesian === false) p.push("suara Indonesia belum terpasang");
  return p;
}

export default function PerangkatPage() {
  const s = useGuard();
  const [devices, setDevices] = useState<Device[] | null>(null);
  const [code, setCode] = useState<{ outlet: string; code: string } | null>(null);
  const { busy, error, run } = useAction();

  const load = useCallback(async () => {
    if (!s.base) return;
    const r = await api<{ devices: Device[] }>("GET", `${s.base}/devices`);
    setDevices((r.devices ?? []).filter((d) => !d.revoked));
  }, [s.base]);
  useEffect(() => {
    load();
  }, [load]);

  if (s.loading || !s.business || devices === null) return <Spinner />;
  const outletName = (id: string) => s.outlets.find((o) => o.id === id)?.name ?? "?";
  const now = Date.now();

  const revoke = (d: Device) => {
    if (!confirm(`Lepas "${d.name}"? HP ini berhenti mengumumkan pembayaran sampai kasir masuk lagi.`)) return;
    run(async () => {
      await api("POST", `${s.base}/devices/${d.id}/revoke`);
      await load();
    }, friendly);
  };
  const pair = (outletId: string) =>
    run(async () => {
      const r = await api<{ code: string }>("POST", `${s.base}/outlets/${outletId}/pairing-codes`, { mode: "kitchen" });
      setCode({ outlet: outletName(outletId), code: r.code });
    }, friendly);

  return (
    <>
      <TopBar title="HP outlet" sub="HP terpasang otomatis saat kasir masuk di aplikasi" />
      <main className="page">
        {error && <p className="error">{error}</p>}
        {devices.length === 0 && (
          <div className="card">
            <p className="muted" style={{ margin: 0 }}>
              Belum ada HP. Pasang aplikasi BarraPOS di HP outlet, lalu kasir masuk dengan email dan password-nya.
            </p>
          </div>
        )}
        {s.outlets.map((o) => {
          const list = devices.filter((d) => d.outlet_id === o.id);
          if (!list.length) return null;
          return (
            <div key={o.id}>
              <div className="section">{o.name}</div>
              <div className="card flush">
                {list.map((d) => {
                  const seen = d.last_seen_at ? new Date(d.last_seen_at).getTime() : 0;
                  const silent = !seen || now - seen > SILENT_AFTER_MS;
                  const p = problems(d.last_health);
                  return (
                    <div className="row" key={d.id}>
                      <span className="dot" style={{ background: silent ? "#dc2626" : p.length ? "#f59e0b" : "#16a34a" }} />
                      <div className="grow">
                        <div className="t">
                          {d.name} <span className="muted small">{d.mode === "kitchen" ? "· dapur" : ""}</span>
                        </div>
                        <div className="s">
                          {silent ? <span className="red">Senyap</span> : "Aktif"}
                          {d.last_seen_at ? ` · terakhir ${shortDate(d.last_seen_at)}` : " · belum pernah terhubung"}
                          {d.last_health?.model ? ` · ${String(d.last_health.model)}` : ""}
                        </div>
                        {p.length > 0 && <div className="s warn">Perlu diperbaiki: {p.join(", ")}</div>}
                      </div>
                      <button className="btn sm danger" onClick={() => revoke(d)} disabled={busy}>
                        Lepas
                      </button>
                    </div>
                  );
                })}
              </div>
            </div>
          );
        })}
        <div className="section">Layar dapur (opsional)</div>
        <div className="card">
          <p className="muted" style={{ marginTop: 0 }}>
            Untuk HP atau tablet tanpa kasir, buat kode pasangan dan masukkan di aplikasi (Pasang dengan kode). Berlaku 10
            menit.
          </p>
          <div className="chips">
            {s.outlets.map((o) => (
              <button key={o.id} className="chip" onClick={() => pair(o.id)} disabled={busy}>
                Kode untuk {o.name}
              </button>
            ))}
          </div>
          {code && (
            <>
              <div className="label">Kode untuk {code.outlet}</div>
              <Copy text={code.code} />
            </>
          )}
        </div>
      </main>
      <Tabs />
    </>
  );
}
