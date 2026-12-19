"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";

import { Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly } from "@/lib/api";
import { roleLabel } from "@/lib/format";
import { useGuard } from "@/lib/session";

export default function AccountPage() {
  const s = useGuard();
  const router = useRouter();
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [done, setDone] = useState(false);
  const { busy, error, run } = useAction();
  if (s.loading || !s.me || !s.business) return <Spinner />;

  const change = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      await api("POST", "/v1/portal/password", { current_password: cur, new_password: next });
      setCur("");
      setNext("");
      setDone(true);
    }, friendly);
  };

  return (
    <>
      <TopBar title="Akun" sub={s.me.email} />
      <main className="page">
        <div className="card">
          <div className="t" style={{ fontWeight: 700 }}>{s.me.name || s.me.email}</div>
          <div className="muted">
            {roleLabel(s.role)} · {s.business.name}
          </div>
          {s.me.memberships.length > 1 && (
            <label className="field" style={{ marginTop: 12 }}>
              <span>Usaha</span>
              <select value={s.business.id} onChange={(e) => s.switchBusiness(e.target.value)}>
                {s.me.memberships.map((m) => (
                  <option key={m.business_id} value={m.business_id}>
                    {m.business_id}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>
        <div className="section">Ganti password</div>
        <form className="card" onSubmit={change}>
          <label className="field">
            <span>Password sekarang</span>
            <input type="password" value={cur} onChange={(e) => setCur(e.target.value)} autoComplete="current-password" required />
          </label>
          <label className="field">
            <span>Password baru</span>
            <input type="password" value={next} onChange={(e) => setNext(e.target.value)} minLength={8} autoComplete="new-password" required />
            <small>Minimal 8 karakter. Sesi di perangkat lain akan keluar.</small>
          </label>
          {error && <p className="error">{error}</p>}
          {done && <p className="green">Password diganti.</p>}
          <button className="btn primary" disabled={busy}>
            Simpan
          </button>
        </form>
        <button
          className="btn block danger"
          onClick={async () => {
            await s.logout();
            router.replace("/login/");
          }}
        >
          Keluar
        </button>
      </main>
      <Tabs />
    </>
  );
}
