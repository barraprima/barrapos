"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";

import { Spinner, useAction } from "@/components/ui";
import { api, friendly, type Business } from "@/lib/api";
import { useGuard } from "@/lib/session";

/** First run: create the business and its first outlet. */
export default function StartPage() {
  const s = useGuard(false);
  const router = useRouter();
  const [biz, setBiz] = useState("");
  const [outlet, setOutlet] = useState("");
  const [tz, setTz] = useState("Asia/Jakarta");
  const { busy, error, run } = useAction();

  useEffect(() => {
    if (!s.loading && s.business) router.replace("/");
  }, [s.loading, s.business, router]);

  if (s.loading || !s.me) return <Spinner />;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      const b = await api<Business>("POST", "/v1/portal/businesses", { name: biz, time_zone: tz });
      await api("POST", `/v1/portal/businesses/${b.id}/outlets`, { name: outlet, time_zone: tz });
      await s.switchBusiness(b.id);
      await s.reload();
      router.replace("/manage/");
    }, friendly);
  };

  return (
    <div className="auth">
      <div className="logo">🏪</div>
      <h1 style={{ fontSize: 26 }}>Siapkan usaha Anda</h1>
      <p className="muted">Nama usaha dan outlet pertama. Outlet lain bisa ditambah nanti.</p>
      <form onSubmit={submit} style={{ marginTop: 20 }}>
        <label className="field">
          <span>Nama usaha</span>
          <input value={biz} onChange={(e) => setBiz(e.target.value)} placeholder="mis. Kopi Senja" required />
        </label>
        <label className="field">
          <span>Nama outlet pertama</span>
          <input value={outlet} onChange={(e) => setOutlet(e.target.value)} placeholder="mis. Tebet" required />
        </label>
        <label className="field">
          <span>Zona waktu</span>
          <select value={tz} onChange={(e) => setTz(e.target.value)}>
            <option value="Asia/Jakarta">WIB (Jakarta)</option>
            <option value="Asia/Makassar">WITA (Makassar)</option>
            <option value="Asia/Jayapura">WIT (Jayapura)</option>
          </select>
        </label>
        {error && <p className="error">{error}</p>}
        <button className="btn primary block" disabled={busy}>
          {busy ? "Menyimpan…" : "Lanjut"}
        </button>
      </form>
    </div>
  );
}
