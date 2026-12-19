"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";

import { useAction } from "@/components/ui";
import { api, friendly, token } from "@/lib/api";
import { useSession } from "@/lib/session";

export default function LoginPage() {
  const s = useSession();
  const router = useRouter();
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const { busy, error, run } = useAction();

  useEffect(() => {
    if (!s.loading && s.me && !s.posOnly) router.replace(s.business ? "/" : "/start/");
  }, [s.loading, s.me, s.posOnly, s.business, router]);

  if (s.posOnly) {
    return (
      <div className="auth">
        <div className="logo">📱</div>
        <h1 style={{ fontSize: 24 }}>Akun kasir dipakai di aplikasi</h1>
        <p className="muted">
          {s.me?.email} adalah akun kasir. Masuk di aplikasi BarraPOS di HP outlet dengan email dan password yang sama.
          Portal hanya untuk pemilik dan manajer.
        </p>
        <button className="btn block" onClick={() => s.logout()}>
          Keluar
        </button>
      </div>
    );
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(async () => {
      const r =
        mode === "login"
          ? await api<{ token: string }>("POST", "/v1/auth/login", { email, password })
          : await api<{ token: string }>("POST", "/v1/auth/signup", { name, email, password });
      token.set(r.token);
      await s.reload();
    }, friendly);
  };

  return (
    <div className="auth">
      <div className="logo">🔊</div>
      <h1 style={{ fontSize: 28 }}>{mode === "login" ? "Masuk portal pemilik" : "Daftar BarraPOS"}</h1>
      <p className="muted">
        {mode === "login"
          ? "Kelola outlet, kasir dan pembayaran QRIS."
          : "Buat akun pemilik. Setelah itu tambahkan outlet dan kasir."}
      </p>
      <form onSubmit={submit} style={{ marginTop: 24 }}>
        {mode === "signup" && (
          <label className="field">
            <span>Nama Anda</span>
            <input value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" required />
          </label>
        )}
        <label className="field">
          <span>Email</span>
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
        </label>
        <label className="field">
          <span>Password</span>
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete={mode === "login" ? "current-password" : "new-password"}
            minLength={mode === "signup" ? 8 : undefined}
            required
          />
          {mode === "signup" && <small>Minimal 8 karakter.</small>}
        </label>
        {error && <p className="error">{error}</p>}
        <button className="btn primary block" disabled={busy}>
          {busy ? "Memproses…" : mode === "login" ? "Masuk" : "Daftar"}
        </button>
      </form>
      <p className="muted" style={{ textAlign: "center", marginTop: 20 }}>
        {mode === "login" ? "Belum punya akun? " : "Sudah punya akun? "}
        <a href="#" onClick={(e) => (e.preventDefault(), setMode(mode === "login" ? "signup" : "login"))}>
          {mode === "login" ? "Daftar" : "Masuk"}
        </a>
      </p>
      <p className="muted small" style={{ textAlign: "center" }}>
        Kasir tidak masuk di sini, tapi di aplikasi BarraPOS di HP outlet.
      </p>
    </div>
  );
}
