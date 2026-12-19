// BarraPOS API client for the owner portal. The session token is kept in
// localStorage and sent as a Bearer token (the portal and the API live on
// different hosts).

export const API_BASE = process.env.NEXT_PUBLIC_API_BASE ?? "https://api.barraprima.com";
const TOKEN_KEY = "barrapos.token";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public requestId = "",
  ) {
    super(message);
  }
}

export const token = {
  get: () => (typeof window === "undefined" ? null : localStorage.getItem(TOKEN_KEY)),
  set: (t: string) => localStorage.setItem(TOKEN_KEY, t),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

export async function api<T = Record<string, unknown>>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  const t = token.get();
  if (t) headers.Authorization = `Bearer ${t}`;
  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "offline", "Tidak bisa terhubung ke server. Cek internet.");
  }
  if (res.status === 204) return {} as T;
  let data: any = {};
  try {
    data = await res.json();
  } catch {
    /* non-JSON error page */
  }
  if (!res.ok) {
    const e = data?.error ?? {};
    throw new ApiError(res.status, e.code ?? "error", e.message ?? `HTTP ${res.status}`, data?.request_id ?? "");
  }
  return data as T;
}

/** Bahasa Indonesia message for an API error. */
export function friendly(err: unknown): string {
  if (!(err instanceof ApiError)) return String(err);
  const map: Record<string, string> = {
    offline: "Tidak bisa terhubung ke server. Cek internet.",
    invalid_login: "Email atau password salah.",
    login_locked: "Terlalu banyak percobaan salah. Tunggu 5 menit.",
    email_taken: "Email ini sudah dipakai.",
    forbidden: "Anda tidak punya akses untuk ini.",
    pos_only: "Akun kasir hanya bisa dipakai di aplikasi BarraPOS di HP outlet.",
    shared_account: "Akun ini juga dipakai di usaha lain, jadi pemiliknya yang menggantinya sendiri.",
    conflict: err.message,
  };
  if (map[err.code]) return map[err.code];
  if (err.message.includes("password must be at least")) return "Password minimal 8 karakter.";
  if (err.message.includes("email is not valid")) return "Email tidak valid.";
  if (err.status >= 500) return `Server bermasalah. Coba lagi. (${err.requestId})`;
  return err.message;
}

// Shapes returned by the API -------------------------------------------

export type Membership = {
  id: string;
  user_id: string;
  business_id: string;
  role: string;
  name: string;
  email?: string;
  phone?: string;
  disabled: boolean;
  scope_group_ids: string[];
  scope_outlet_ids: string[];
};
export type Me = { user_id: string; email: string; name: string; memberships: Membership[] };
export type Business = { id: string; name: string; time_zone: string; business_day_cutoff: string };
export type Outlet = {
  id: string;
  business_id: string;
  name: string;
  time_zone: string;
  business_day_cutoff: string;
  settlement_mode: string;
  group_id?: string;
  address: string;
  npwpd: string;
  service_rate_bp: number;
  pb1_rate_bp: number;
  plan: string;
  pro: boolean;
  pro_trial_until?: string;
};
export type MenuOption = { id: string; name: string; price_delta: number };
export type OptionGroup = { id: string; name: string; min_select: number; max_select: number; options: MenuOption[] };
export type MenuItem = {
  id: string;
  category_id?: string;
  outlet_id?: string;
  name: string;
  description?: string;
  base_price: number;
  price: number;
  outlet_price?: number;
  hidden: boolean;
  available: boolean;
  sort: number;
  option_groups: OptionGroup[];
};
export type Category = { id: string; name: string; sort: number };
export type Menu = { outlet_id: string; version: string; categories: Category[]; items: MenuItem[] };
/** POS profile: the name on shifts and transactions. */
export type Staff = { id: string; user_id: string; name: string };
export type Entry = {
  id: string;
  outlet_id?: string;
  business_day: string;
  method: "cash" | "qris_static" | "qris_dynamic";
  kind: string;
  amount: number;
  payment_id?: string;
  shift_id?: string;
  member_id?: string;
  issuer?: string;
  note?: string;
  occurred_at: string;
};
export type SummaryRow = { outlet_id: string; business_day: string; method: string; gross: number; count: number };
export type Device = {
  id: string;
  outlet_id: string;
  name: string;
  mode: string;
  revoked: boolean;
  last_seen_at?: string;
  last_health?: Record<string, unknown>;
  created_at: string;
};
export type Shift = {
  id: string;
  outlet_id: string;
  member_name: string;
  opened_at: string;
  opening_cash: number;
  cash_sales: number;
  expected_cash: number;
  closed_at?: string;
  counted_cash?: number;
  variance?: number;
  variance_reason?: string;
};
