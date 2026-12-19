"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type Staff } from "@/lib/api";
import { useGuard } from "@/lib/session";

type Form = { id?: string; name: string; email: string; password: string; outlet_ids: string[] };

export default function KasirPage() {
  const s = useGuard();
  const [staff, setStaff] = useState<Staff[] | null>(null);
  const [form, setForm] = useState<Form | null>(null);
  const { busy, error, setError, run } = useAction();

  const load = useCallback(async () => {
    if (!s.base) return;
    const r = await api<{ staff: Staff[] }>("GET", `${s.base}/staff`);
    setStaff(r.staff ?? []);
  }, [s.base]);
  useEffect(() => {
    load();
  }, [load]);

  if (s.loading || !s.business || staff === null) return <Spinner />;
  const outletName = (id: string) => s.outlets.find((o) => o.id === id)?.name ?? "?";

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!form) return;
    if (!form.outlet_ids.length) return setError("Pilih minimal satu outlet.");
    run(async () => {
      if (form.id) {
        await api("PATCH", `${s.base}/staff/${form.id}`, {
          name: form.name,
          email: form.email,
          password: form.password || undefined,
        });
      } else {
        await api("POST", `${s.base}/staff`, form);
      }
      setForm(null);
      await load();
    }, friendly);
  };

  const toggle = (st: Staff) =>
    run(async () => {
      await api("PATCH", `${s.base}/staff/${st.id}`, { active: !st.active });
      await load();
    }, friendly);

  return (
    <>
      <TopBar
        title="Kasir"
        sub="Kasir masuk di aplikasi dengan email dan password ini"
        action={
          <button className="btn primary sm" onClick={() => setForm({ name: "", email: "", password: "", outlet_ids: s.outlets.length === 1 ? [s.outlets[0].id] : [] })}>
            + Kasir
          </button>
        }
      />
      <main className="page">
        {error && !form && <p className="error">{error}</p>}
        {staff.length === 0 ? (
          <div className="card">
            <h2>Belum ada kasir</h2>
            <p className="muted">
              Buat akun untuk tiap kasir. Mereka masuk sendiri di HP outlet, buka shift, lalu mulai menerima pembayaran.
            </p>
          </div>
        ) : (
          <div className="card flush">
            {staff.map((st) => (
              <div className="row" key={st.id}>
                <div className="grow">
                  <div className="t">
                    {st.name} {!st.active && <span className="badge off">nonaktif</span>}
                  </div>
                  <div className="s">{st.email || "belum ada email (login PIN lama)"}</div>
                  <div className="s">{st.outlet_ids.map(outletName).join(", ")}</div>
                </div>
                <button className="btn sm" onClick={() => setForm({ id: st.id, name: st.name, email: st.email, password: "", outlet_ids: st.outlet_ids })}>
                  Ubah
                </button>
                <button className={`btn sm ${st.active ? "danger" : ""}`} onClick={() => toggle(st)} disabled={busy}>
                  {st.active ? "Nonaktifkan" : "Aktifkan"}
                </button>
              </div>
            ))}
          </div>
        )}
      </main>
      {form && (
        <Sheet title={form.id ? "Ubah kasir" : "Kasir baru"} onClose={() => setForm(null)}>
          <form onSubmit={save}>
            <label className="field">
              <span>Nama</span>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
            </label>
            <label className="field">
              <span>Email untuk masuk</span>
              <input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required autoComplete="off" />
            </label>
            <label className="field">
              <span>{form.id ? "Password baru (kosongkan bila tetap)" : "Password"}</span>
              <input
                type="text"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                minLength={8}
                required={!form.id}
                autoComplete="new-password"
              />
              <small>Minimal 8 karakter. Berikan ke kasir. Mengganti password membuat kasir keluar dari HP.</small>
            </label>
            {!form.id && (
              <div className="field checks">
                <span>Outlet</span>
                {s.outlets.map((o) => (
                  <label key={o.id}>
                    <input
                      type="checkbox"
                      checked={form.outlet_ids.includes(o.id)}
                      onChange={(e) =>
                        setForm({
                          ...form,
                          outlet_ids: e.target.checked ? [...form.outlet_ids, o.id] : form.outlet_ids.filter((x) => x !== o.id),
                        })
                      }
                    />
                    {o.name}
                  </label>
                ))}
              </div>
            )}
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setForm(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                {busy ? "Menyimpan…" : "Simpan"}
              </button>
            </div>
          </form>
        </Sheet>
      )}
      <Tabs />
    </>
  );
}
