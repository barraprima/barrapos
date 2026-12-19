"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type Membership } from "@/lib/api";
import { roleLabel } from "@/lib/format";
import { isAdmin, useGuard } from "@/lib/session";

type Form = { id?: string; name: string; email: string; password: string; role: string; outlet_ids: string[] };

const ROLE_HELP: Record<string, string> = {
  cashier: "Hanya aplikasi kasir di outlet-nya. Tidak bisa membuka portal.",
  outlet_manager: "Aplikasi kasir dan portal untuk outlet-nya: laporan, kasir, HP.",
  admin: "Semua outlet, kecuali menambah admin atau pemilik lain.",
};

/** Tim: everyone with access, one account per person, role decides where they go. */
export default function TeamPage() {
  const s = useGuard();
  const [members, setMembers] = useState<Membership[] | null>(null);
  const [form, setForm] = useState<Form | null>(null);
  const { busy, error, setError, run } = useAction();

  const load = useCallback(async () => {
    if (!s.base) return;
    const r = await api<{ members: Membership[] }>("GET", `${s.base}/members`);
    setMembers(r.members ?? []);
  }, [s.base]);
  useEffect(() => {
    load();
  }, [load]);

  if (s.loading || !s.business || !s.me || members === null) return <Spinner />;
  const outletName = (id: string) => s.outlets.find((o) => o.id === id)?.name ?? "?";
  const roles = s.role === "owner" ? ["cashier", "outlet_manager", "admin"] : isAdmin(s.role) ? ["cashier", "outlet_manager"] : ["cashier"];
  const needsOutlets = (role: string) => role === "cashier" || role === "outlet_manager";

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!form) return;
    if (needsOutlets(form.role) && !form.outlet_ids.length) return setError("Pilih minimal satu outlet.");
    run(async () => {
      if (form.id) {
        await api("PATCH", `${s.base}/members/${form.id}`, {
          name: form.name || undefined,
          password: form.password || undefined,
          outlet_ids: needsOutlets(form.role) ? form.outlet_ids : undefined,
        });
      } else {
        await api("POST", `${s.base}/members`, {
          name: form.name,
          email: form.email,
          password: form.password,
          role: form.role,
          outlet_ids: needsOutlets(form.role) ? form.outlet_ids : undefined,
        });
      }
      setForm(null);
      await load();
    }, friendly);
  };

  const toggle = (m: Membership) =>
    run(async () => {
      await api("PATCH", `${s.base}/members/${m.id}`, { disabled: !m.disabled });
      await load();
    }, friendly);

  const order = ["owner", "admin", "area_manager", "outlet_manager", "cashier"];
  const sorted = [...members].sort((a, b) => order.indexOf(a.role) - order.indexOf(b.role) || a.name.localeCompare(b.name));
  const scope = (m: Membership) =>
    m.role === "owner" || m.role === "admin"
      ? "Semua outlet"
      : m.role === "area_manager"
        ? `${m.scope_group_ids.length} grup outlet`
        : m.scope_outlet_ids.map(outletName).join(", ");

  return (
    <>
      <TopBar
        title="Tim"
        sub="Satu akun per orang. Peran menentukan aplikasi dan portal."
        action={
          <button
            className="btn primary sm"
            onClick={() =>
              setForm({ name: "", email: "", password: "", role: "cashier", outlet_ids: s.outlets.length === 1 ? [s.outlets[0].id] : [] })
            }
          >
            + Orang
          </button>
        }
      />
      <main className="page">
        {error && !form && <p className="error">{error}</p>}
        <div className="card flush">
          {sorted.map((m) => {
            const self = m.user_id === s.me!.user_id;
            const canEdit = !self && (m.role === "cashier" || (isAdmin(s.role) && m.role === "outlet_manager") || (s.role === "owner" && m.role !== "owner"));
            return (
              <div className="row" key={m.id}>
                <div className="grow">
                  <div className="t">
                    {m.name || m.email || m.phone} {self && <span className="muted small">(Anda)</span>}{" "}
                    {m.disabled && <span className="badge off">nonaktif</span>}
                  </div>
                  <div className="s">
                    <span className={`badge ${m.role === "cashier" ? "off" : "ok"}`} style={{ marginRight: 6 }}>
                      {roleLabel(m.role)}
                    </span>
                    {scope(m)}
                  </div>
                  <div className="s">{m.email || m.phone}</div>
                </div>
                {canEdit && (
                  <>
                    <button
                      className="btn sm"
                      onClick={() =>
                        setForm({ id: m.id, name: m.name, email: m.email ?? "", password: "", role: m.role, outlet_ids: m.scope_outlet_ids })
                      }
                    >
                      Ubah
                    </button>
                    <button className={`btn sm ${m.disabled ? "" : "danger"}`} onClick={() => toggle(m)} disabled={busy}>
                      {m.disabled ? "Aktifkan" : "Nonaktifkan"}
                    </button>
                  </>
                )}
              </div>
            );
          })}
        </div>
        <p className="muted small">
          Kasir masuk di aplikasi BarraPOS dengan email dan password ini, lalu langsung bisa buka shift. Pemilik dan manajer
          bisa memakai akun yang sama di aplikasi dan di portal.
        </p>
      </main>
      {form && (
        <Sheet title={form.id ? "Ubah akses" : "Tambah orang"} onClose={() => setForm(null)}>
          <form onSubmit={save}>
            {!form.id && (
              <label className="field">
                <span>Peran</span>
                <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
                  {roles.map((r) => (
                    <option key={r} value={r}>
                      {roleLabel(r)}
                    </option>
                  ))}
                </select>
                <small>{ROLE_HELP[form.role]}</small>
              </label>
            )}
            <label className="field">
              <span>Nama</span>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required={!form.id} />
            </label>
            {!form.id && (
              <label className="field">
                <span>Email untuk masuk</span>
                <input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required autoComplete="off" />
                <small>Kalau orang ini sudah punya akun BarraPOS, password-nya tetap; kosongkan kolom password.</small>
              </label>
            )}
            <label className="field">
              <span>{form.id ? "Password baru (kosongkan bila tetap)" : "Password"}</span>
              <input
                type="text"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                minLength={8}
                autoComplete="new-password"
              />
              <small>Minimal 8 karakter. Mengganti password membuat orang ini keluar dari aplikasi dan portal.</small>
            </label>
            {needsOutlets(form.role) && (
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
