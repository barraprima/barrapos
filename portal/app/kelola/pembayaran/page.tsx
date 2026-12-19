"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Copy, Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type PaymentAccount, type StaticQR } from "@/lib/api";
import { useGuard } from "@/lib/session";

type AccForm = { environment: string; merchant_id: string; server_key: string; signature_secret_key: string; outlet_id: string };
type QRForm = { account_id: string; provider_qr_ref: string; scope: string; outlet_id: string; announce: string[] };

export default function PembayaranPage() {
  const s = useGuard();
  const [accounts, setAccounts] = useState<PaymentAccount[] | null>(null);
  const [qrs, setQrs] = useState<StaticQR[]>([]);
  const [acc, setAcc] = useState<AccForm | null>(null);
  const [sig, setSig] = useState<{ id: string; key: string } | null>(null);
  const [qr, setQr] = useState<QRForm | null>(null);
  const { busy, error, run } = useAction();

  const load = useCallback(async () => {
    if (!s.base) return;
    const [a, q] = await Promise.all([
      api<{ items: PaymentAccount[] }>("GET", `${s.base}/payment-accounts`),
      api<{ items: StaticQR[] }>("GET", `${s.base}/static-qrs`),
    ]);
    setAccounts(a.items ?? []);
    setQrs(q.items ?? []);
  }, [s.base]);
  useEffect(() => {
    load();
  }, [load]);

  if (s.loading || !s.business || accounts === null) return <Spinner />;
  const outletName = (id?: string) => (id ? s.outlets.find((o) => o.id === id)?.name ?? "?" : "");
  const ownAccountOutlets = s.outlets.filter((o) => o.settlement_mode === "own_account");

  const connect = (e: FormEvent) => {
    e.preventDefault();
    if (!acc) return;
    run(async () => {
      await api("POST", `${s.base}/payment-accounts`, { provider: "midtrans", ...acc, outlet_id: acc.outlet_id || undefined });
      setAcc(null);
      await load();
    }, friendly);
  };
  const saveSig = (e: FormEvent) => {
    e.preventDefault();
    if (!sig) return;
    run(async () => {
      await api("PUT", `${s.base}/payment-accounts/${sig.id}/signature-key`, { signature_secret_key: sig.key });
      setSig(null);
      await load();
    }, friendly);
  };
  const addQR = (e: FormEvent) => {
    e.preventDefault();
    if (!qr) return;
    run(async () => {
      await api("POST", `${s.base}/static-qrs`, {
        account_id: qr.account_id,
        provider_qr_ref: qr.provider_qr_ref,
        scope: qr.scope,
        outlet_id: qr.scope === "outlet" ? qr.outlet_id : undefined,
        announce_outlet_ids: qr.scope === "business" ? qr.announce : undefined,
      });
      setQr(null);
      await load();
    }, friendly);
  };
  const disconnect = (a: PaymentAccount) => {
    if (!confirm("Putuskan akun Midtrans ini? QRIS baru tidak bisa dibuat sampai akun lain dihubungkan.")) return;
    run(async () => {
      await api("DELETE", `${s.base}/payment-accounts/${a.id}`);
      await load();
    }, friendly);
  };

  return (
    <>
      <TopBar title="Pembayaran QRIS" sub="Uang masuk langsung dari Midtrans ke rekening Anda" />
      <main className="page">
        {error && !acc && !sig && !qr && <p className="error">{error}</p>}
        <div className="section">Akun Midtrans</div>
        {accounts.length === 0 && (
          <div className="card">
            <h2>Belum terhubung</h2>
            <p className="muted">
              Daftar di Midtrans (dashboard.midtrans.com), selesaikan verifikasi usaha, lalu salin Server Key dan Signature
              Secret Key dari <b>Settings → Access Keys</b>.
            </p>
            <button className="btn primary" onClick={() => setAcc({ environment: "sandbox", merchant_id: "", server_key: "", signature_secret_key: "", outlet_id: "" })}>
              Hubungkan Midtrans
            </button>
          </div>
        )}
        {accounts.map((a) => (
          <div className="card" key={a.id}>
            <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
              <h2 className="grow">
                Midtrans {a.outlet_id ? `· ${outletName(a.outlet_id)}` : "· semua outlet"}
              </h2>
              <span className={`badge ${a.environment === "production" ? "ok" : "warn"}`}>{a.environment}</span>
            </div>
            <p className="muted small">
              Merchant {a.merchant_id || "—"} · Server Key {a.key_hint} ·{" "}
              {a.has_signature_key ? "Signature Key tersimpan" : <span className="red">Signature Key belum diisi</span>}
            </p>
            {a.notification_url && (
              <>
                <div className="label" style={{ marginBottom: 6 }}>
                  Tempel URL ini di Midtrans: <b>Settings → Payment → Notification URL</b>
                </div>
                <Copy text={a.notification_url} />
              </>
            )}
            <div className="actions" style={{ marginTop: 12 }}>
              <button className="btn sm" onClick={() => setSig({ id: a.id, key: "" })}>
                {a.has_signature_key ? "Ganti Signature Key" : "Isi Signature Key"}
              </button>
              <button className="btn sm danger" onClick={() => disconnect(a)}>
                Putuskan
              </button>
            </div>
          </div>
        ))}
        {accounts.length > 0 && ownAccountOutlets.some((o) => !accounts.find((a) => a.outlet_id === o.id)) && (
          <button className="btn block" onClick={() => setAcc({ environment: "sandbox", merchant_id: "", server_key: "", signature_secret_key: "", outlet_id: ownAccountOutlets[0].id })}>
            + Akun Midtrans untuk outlet rekening sendiri
          </button>
        )}

        <div className="section">QRIS stiker (statis)</div>
        <div className="card">
          <p className="muted" style={{ marginTop: 0 }}>
            Buat GoPay Static QRIS di dashboard Midtrans (menu Static QRIS), cetak, lalu daftarkan identifier-nya di sini agar
            pembayaran ke stiker diumumkan di HP outlet yang tepat.
          </p>
          {qrs.map((x) => (
            <div className="row" key={x.id} style={{ padding: "10px 0" }}>
              <div className="grow">
                <div className="t">{x.provider_qr_ref}</div>
                <div className="s">
                  {x.scope === "outlet" ? `Outlet ${outletName(x.outlet_id)}` : `Tingkat usaha · diumumkan di ${x.announce_outlet_ids.map(outletName).join(", ")}`}
                </div>
              </div>
              <span className="badge off">{x.provider}</span>
            </div>
          ))}
          <button
            className="btn sm"
            disabled={!accounts.length}
            onClick={() => setQr({ account_id: accounts[0]?.id ?? "", provider_qr_ref: "", scope: "outlet", outlet_id: s.outlets[0]?.id ?? "", announce: [] })}
          >
            + Daftarkan QRIS stiker
          </button>
        </div>
      </main>

      {acc && (
        <Sheet title="Hubungkan Midtrans" onClose={() => setAcc(null)}>
          <form onSubmit={connect}>
            <label className="field">
              <span>Lingkungan</span>
              <select value={acc.environment} onChange={(e) => setAcc({ ...acc, environment: e.target.value })}>
                <option value="sandbox">Sandbox (uji coba)</option>
                <option value="production">Production (uang asli)</option>
              </select>
            </label>
            {ownAccountOutlets.length > 0 && (
              <label className="field">
                <span>Untuk</span>
                <select value={acc.outlet_id} onChange={(e) => setAcc({ ...acc, outlet_id: e.target.value })}>
                  <option value="">Semua outlet rekening pusat</option>
                  {ownAccountOutlets.map((o) => (
                    <option key={o.id} value={o.id}>
                      {o.name} (rekening sendiri)
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label className="field">
              <span>Merchant ID</span>
              <input value={acc.merchant_id} onChange={(e) => setAcc({ ...acc, merchant_id: e.target.value })} placeholder="mis. G123456789" />
            </label>
            <label className="field">
              <span>Server Key</span>
              <input value={acc.server_key} onChange={(e) => setAcc({ ...acc, server_key: e.target.value })} required autoComplete="off" />
              <small>Dicek ke Midtrans lalu disimpan terenkripsi. Tidak pernah ditampilkan lagi.</small>
            </label>
            <label className="field">
              <span>Signature Secret Key</span>
              <input value={acc.signature_secret_key} onChange={(e) => setAcc({ ...acc, signature_secret_key: e.target.value })} autoComplete="off" />
              <small>Untuk memastikan notifikasi pembayaran benar dari Midtrans.</small>
            </label>
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setAcc(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                {busy ? "Mengecek key…" : "Hubungkan"}
              </button>
            </div>
          </form>
        </Sheet>
      )}
      {sig && (
        <Sheet title="Signature Secret Key" onClose={() => setSig(null)}>
          <form onSubmit={saveSig}>
            <label className="field">
              <span>Dari Midtrans: Settings → Access Keys</span>
              <input value={sig.key} onChange={(e) => setSig({ ...sig, key: e.target.value })} required autoComplete="off" />
            </label>
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setSig(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                Simpan
              </button>
            </div>
          </form>
        </Sheet>
      )}
      {qr && (
        <Sheet title="Daftarkan QRIS stiker" onClose={() => setQr(null)}>
          <form onSubmit={addQR}>
            <label className="field">
              <span>Identifier QRIS di Midtrans</span>
              <input value={qr.provider_qr_ref} onChange={(e) => setQr({ ...qr, provider_qr_ref: e.target.value })} required placeholder="mis. KASIR-TEBET" />
            </label>
            {accounts.length > 1 && (
              <label className="field">
                <span>Akun Midtrans</span>
                <select value={qr.account_id} onChange={(e) => setQr({ ...qr, account_id: e.target.value })}>
                  {accounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.outlet_id ? outletName(a.outlet_id) : "Semua outlet"} · {a.merchant_id || a.key_hint}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label className="field">
              <span>Dipasang di</span>
              <select value={qr.scope} onChange={(e) => setQr({ ...qr, scope: e.target.value })}>
                <option value="outlet">Satu outlet</option>
                <option value="business">Tingkat usaha (beberapa outlet)</option>
              </select>
            </label>
            {qr.scope === "outlet" ? (
              <label className="field">
                <span>Outlet</span>
                <select value={qr.outlet_id} onChange={(e) => setQr({ ...qr, outlet_id: e.target.value })}>
                  {s.outlets.map((o) => (
                    <option key={o.id} value={o.id}>
                      {o.name}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <div className="field checks">
                <span>Umumkan di outlet</span>
                {s.outlets
                  .filter((o) => o.settlement_mode === "central")
                  .map((o) => (
                    <label key={o.id}>
                      <input
                        type="checkbox"
                        checked={qr.announce.includes(o.id)}
                        onChange={(e) =>
                          setQr({ ...qr, announce: e.target.checked ? [...qr.announce, o.id] : qr.announce.filter((x) => x !== o.id) })
                        }
                      />
                      {o.name}
                    </label>
                  ))}
              </div>
            )}
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setQr(null)}>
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
