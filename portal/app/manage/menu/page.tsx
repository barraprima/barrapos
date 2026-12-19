"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";

import { Sheet, Spinner, Tabs, TopBar, useAction } from "@/components/ui";
import { api, friendly, type Menu, type MenuItem } from "@/lib/api";
import { rupiah } from "@/lib/format";
import { isAdmin, useGuard } from "@/lib/session";

type GroupForm = { name: string; required: boolean; max: number; options: { name: string; price_delta: string }[] };
type ItemForm = {
  id?: string;
  name: string;
  category_id: string;
  base_price: string;
  description: string;
  outlet_price: string;
  groups: GroupForm[];
};

const num = (v: string) => Number(v.replace(/\D/g, "") || 0);

/** Menu: items per category, outlet price and stock, variants and add-ons. */
export default function MenuPage() {
  const s = useGuard();
  const [outlet, setOutlet] = useState("");
  const [menu, setMenu] = useState<Menu | null>(null);
  const [form, setForm] = useState<ItemForm | null>(null);
  const [catName, setCatName] = useState<string | null>(null);
  const { busy, error, setError, run } = useAction();

  useEffect(() => {
    if (!outlet && s.outlets.length) setOutlet(s.outlets[0].id);
  }, [s.outlets, outlet]);

  const load = useCallback(async () => {
    if (!s.base || !outlet) return;
    setMenu(await api<Menu>("GET", `${s.base}/menu?outlet_id=${outlet}`));
  }, [s.base, outlet]);
  useEffect(() => {
    load();
  }, [load]);

  if (s.loading || !s.business || !menu) return <Spinner />;
  const admin = isAdmin(s.role);
  const outletName = s.outlets.find((o) => o.id === outlet)?.name ?? "";

  const toggle = (it: MenuItem) =>
    run(async () => {
      await api("PUT", `${s.base}/items/${it.id}/outlets/${outlet}`, {
        price: it.outlet_price ?? null,
        hidden: it.hidden,
        available: !it.available,
      });
      await load();
    }, friendly);

  const edit = (it?: MenuItem) =>
    setForm(
      it
        ? {
            id: it.id,
            name: it.name,
            category_id: it.category_id ?? "",
            base_price: String(it.base_price),
            description: it.description ?? "",
            outlet_price: it.outlet_price != null ? String(it.outlet_price) : "",
            groups: it.option_groups.map((g) => ({
              name: g.name,
              required: g.min_select > 0,
              max: g.max_select,
              options: g.options.map((o) => ({ name: o.name, price_delta: String(o.price_delta) })),
            })),
          }
        : { name: "", category_id: menu.categories[0]?.id ?? "", base_price: "", description: "", outlet_price: "", groups: [] },
    );

  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!form) return;
    for (const g of form.groups) {
      if (!g.name.trim() || !g.options.some((o) => o.name.trim())) return setError("Setiap pilihan butuh nama dan minimal satu opsi.");
    }
    run(async () => {
      const body = {
        name: form.name,
        category_id: form.category_id,
        base_price: num(form.base_price),
        description: form.description,
        option_groups: form.groups.map((g) => {
          const options = g.options.filter((o) => o.name.trim()).map((o) => ({ name: o.name.trim(), price_delta: num(o.price_delta) }));
          return {
            name: g.name.trim(),
            min_select: g.required ? 1 : 0,
            max_select: g.required ? 1 : Math.min(Math.max(1, g.max), options.length),
            options,
          };
        }),
      };
      let id = form.id;
      if (id) await api("PUT", `${s.base}/items/${id}`, body);
      else id = (await api<{ id: string }>("POST", `${s.base}/items`, body)).id;
      const current = menu.items.find((x) => x.id === id);
      const outletPrice = form.outlet_price.trim() === "" ? null : num(form.outlet_price);
      if ((current?.outlet_price ?? null) !== outletPrice) {
        await api("PUT", `${s.base}/items/${id}/outlets/${outlet}`, {
          price: outletPrice,
          hidden: current?.hidden ?? false,
          available: current?.available ?? true,
        });
      }
      setForm(null);
      await load();
    }, friendly);
  };

  const remove = () => {
    if (!form?.id || !confirm(`Hapus ${form.name} dari menu semua outlet? Riwayat pesanan tetap tersimpan.`)) return;
    run(async () => {
      await api("DELETE", `${s.base}/items/${form.id}`);
      setForm(null);
      await load();
    }, friendly);
  };

  const addCategory = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      await api("POST", `${s.base}/categories`, { name: catName, sort: menu.categories.length + 1 });
      setCatName(null);
      await load();
    }, friendly);
  };

  const groups = [...menu.categories.map((c) => ({ id: c.id, name: c.name })), { id: "", name: "Tanpa kategori" }];
  const setGroup = (i: number, g: Partial<GroupForm>) =>
    form && setForm({ ...form, groups: form.groups.map((x, j) => (j === i ? { ...x, ...g } : x)) });

  return (
    <>
      <TopBar
        title="Menu"
        sub={`Harga dan stok untuk ${outletName}`}
        action={
          admin && (
            <button className="btn primary sm" onClick={() => edit()}>
              + Item
            </button>
          )
        }
      />
      <main className="page">
        {s.outlets.length > 1 && (
          <select value={outlet} onChange={(e) => setOutlet(e.target.value)} style={{ marginBottom: 12 }}>
            {s.outlets.map((o) => (
              <option key={o.id} value={o.id}>
                Harga & stok untuk {o.name}
              </option>
            ))}
          </select>
        )}
        {error && !form && <p className="error">{error}</p>}
        {menu.items.length === 0 && (
          <div className="card">
            <h2>Menu masih kosong</h2>
            <p className="muted">Buat kategori (mis. Kopi, Makanan), lalu tambah item. Menu langsung tampil di aplikasi kasir outlet Pro.</p>
          </div>
        )}
        {groups.map((g) => {
          const items = menu.items.filter((i) => (i.category_id ?? "") === g.id);
          if (!items.length && g.id === "") return null;
          return (
            <div key={g.id || "none"}>
              <div className="section">{g.name}</div>
              <div className="card flush">
                {items.length === 0 && (
                  <div className="row">
                    <span className="muted">Belum ada item</span>
                  </div>
                )}
                {items.map((it) => (
                  <div className="row" key={it.id}>
                    <div className="grow" style={{ cursor: admin ? "pointer" : "default", opacity: it.available ? 1 : 0.6 }} onClick={() => admin && edit(it)}>
                      <div className="t">{it.name}</div>
                      <div className="s">
                        {rupiah(it.price)}
                        {it.outlet_price != null && ` di ${outletName} (umum ${rupiah(it.base_price)})`}
                        {it.option_groups.length > 0 && ` · ${it.option_groups.map((x) => x.name).join(", ")}`}
                        {!it.available && " · habis"}
                      </div>
                    </div>
                    <label className="small muted" style={{ display: "flex", alignItems: "center", gap: 6 }}>
                      <input type="checkbox" checked={it.available} onChange={() => toggle(it)} disabled={busy} style={{ width: 20, height: 20 }} />
                      Tersedia
                    </label>
                  </div>
                ))}
              </div>
            </div>
          );
        })}
        {admin && (
          <button className="btn block" onClick={() => setCatName("")}>
            + Kategori
          </button>
        )}
        <p className="muted small">Perubahan langsung tampil di aplikasi kasir outlet. Kasir juga bisa menandai item habis dari HP (tekan lama).</p>
      </main>

      {catName !== null && (
        <Sheet title="Kategori baru" onClose={() => setCatName(null)}>
          <form onSubmit={addCategory}>
            <label className="field">
              <span>Nama kategori</span>
              <input value={catName} onChange={(e) => setCatName(e.target.value)} placeholder="mis. Kopi" required autoFocus />
            </label>
            {error && <p className="error">{error}</p>}
            <div className="actions">
              <button type="button" className="btn" onClick={() => setCatName(null)}>
                Batal
              </button>
              <button className="btn primary" disabled={busy}>
                Simpan
              </button>
            </div>
          </form>
        </Sheet>
      )}

      {form && (
        <Sheet title={form.id ? "Ubah item" : "Item baru"} onClose={() => setForm(null)}>
          <form onSubmit={save}>
            <label className="field">
              <span>Nama</span>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required maxLength={80} />
            </label>
            <div className="grid2">
              <label className="field">
                <span>Kategori</span>
                <select value={form.category_id} onChange={(e) => setForm({ ...form, category_id: e.target.value })}>
                  <option value="">Tanpa kategori</option>
                  {menu.categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span>Harga (semua outlet)</span>
                <input inputMode="numeric" value={form.base_price} onChange={(e) => setForm({ ...form, base_price: e.target.value })} required placeholder="22000" />
              </label>
            </div>
            <label className="field">
              <span>Harga khusus di {outletName} (opsional)</span>
              <input inputMode="numeric" value={form.outlet_price} onChange={(e) => setForm({ ...form, outlet_price: e.target.value })} placeholder="kosongkan = harga umum" />
            </label>
            <div className="section" style={{ marginTop: 8 }}>
              Pilihan (varian & tambahan)
            </div>
            {form.groups.map((g, i) => (
              <div className="card" key={i} style={{ background: "var(--bg)" }}>
                <div className="grid2">
                  <input value={g.name} onChange={(e) => setGroup(i, { name: e.target.value })} placeholder="mis. Suhu / Tambahan" />
                  <select value={g.required ? "1" : "0"} onChange={(e) => setGroup(i, { required: e.target.value === "1" })}>
                    <option value="1">Pilih 1 (wajib)</option>
                    <option value="0">Opsional, boleh beberapa</option>
                  </select>
                </div>
                {g.options.map((o, j) => (
                  <div className="grid2" key={j} style={{ marginTop: 8 }}>
                    <input
                      value={o.name}
                      onChange={(e) => setGroup(i, { options: g.options.map((x, k) => (k === j ? { ...x, name: e.target.value } : x)) })}
                      placeholder="mis. Es / Extra shot"
                    />
                    <input
                      inputMode="numeric"
                      value={o.price_delta}
                      onChange={(e) => setGroup(i, { options: g.options.map((x, k) => (k === j ? { ...x, price_delta: e.target.value } : x)) })}
                      placeholder="+ harga (0)"
                    />
                  </div>
                ))}
                <div className="actions">
                  <button type="button" className="btn sm" onClick={() => setGroup(i, { options: [...g.options, { name: "", price_delta: "" }], max: g.options.length + 1 })}>
                    + Opsi
                  </button>
                  <button type="button" className="btn sm danger" onClick={() => setForm({ ...form, groups: form.groups.filter((_, k) => k !== i) })}>
                    Hapus pilihan
                  </button>
                </div>
              </div>
            ))}
            <button
              type="button"
              className="btn block"
              onClick={() => setForm({ ...form, groups: [...form.groups, { name: "", required: true, max: 1, options: [{ name: "", price_delta: "" }] }] })}
            >
              + Pilihan
            </button>
            {error && <p className="error">{error}</p>}
            <div className="actions" style={{ marginTop: 16 }}>
              {form.id && (
                <button type="button" className="btn danger" onClick={remove}>
                  Hapus
                </button>
              )}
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
