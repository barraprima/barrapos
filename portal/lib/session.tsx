"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";

import { api, token, type Business, type Me, type Outlet } from "./api";

const BIZ_KEY = "barrapos.business";

type SessionState = {
  loading: boolean;
  /** Signed in, but only with cashier roles: the portal is closed to them. */
  posOnly: boolean;
  me: Me | null;
  business: Business | null;
  role: string;
  outlets: Outlet[];
  /** API path prefix for the current business. */
  base: string;
  reload: () => Promise<void>;
  reloadOutlets: () => Promise<void>;
  switchBusiness: (id: string) => Promise<void>;
  logout: () => Promise<void>;
};

const Ctx = createContext<SessionState | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [posOnly, setPosOnly] = useState(false);
  const [me, setMe] = useState<Me | null>(null);
  const [business, setBusiness] = useState<Business | null>(null);
  const [role, setRole] = useState("");
  const [outlets, setOutlets] = useState<Outlet[]>([]);

  const loadBusiness = useCallback(async (id: string) => {
    const b = await api<{ business: Business; role: string }>("GET", `/v1/portal/businesses/${id}`);
    const o = await api<{ outlets: Outlet[] }>("GET", `/v1/portal/businesses/${id}/outlets`);
    setBusiness(b.business);
    setRole(b.role);
    setOutlets(o.outlets ?? []);
    localStorage.setItem(BIZ_KEY, id);
  }, []);

  const reload = useCallback(async () => {
    if (!token.get()) {
      setMe(null);
      setLoading(false);
      return;
    }
    try {
      const m = await api<Me>("GET", "/v1/portal/me");
      setMe(m);
      const saved = localStorage.getItem(BIZ_KEY);
      const portal = m.memberships.filter((x) => x.role !== "cashier");
      setPosOnly(m.memberships.length > 0 && portal.length === 0);
      const pick = portal.find((x) => x.business_id === saved) ?? portal[0];
      if (pick) await loadBusiness(pick.business_id);
      else setBusiness(null);
    } catch {
      token.clear();
      setMe(null);
    } finally {
      setLoading(false);
    }
  }, [loadBusiness]);

  useEffect(() => {
    reload();
  }, [reload]);

  const value: SessionState = {
    loading,
    posOnly,
    me,
    business,
    role,
    outlets,
    base: business ? `/v1/portal/businesses/${business.id}` : "",
    reload,
    reloadOutlets: async () => {
      if (business) await loadBusiness(business.id);
    },
    switchBusiness: loadBusiness,
    logout: async () => {
      try {
        await api("POST", "/v1/auth/logout");
      } catch {
        /* already gone */
      }
      token.clear();
      localStorage.removeItem(BIZ_KEY);
      setMe(null);
      setBusiness(null);
    },
  };
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useSession(): SessionState {
  const s = useContext(Ctx);
  if (!s) throw new Error("useSession outside SessionProvider");
  return s;
}

/** Sends signed-out visitors to /masuk and owners without a business to /mulai. */
export function useGuard(needBusiness = true) {
  const s = useSession();
  const router = useRouter();
  useEffect(() => {
    if (s.loading) return;
    if (!s.me || s.posOnly) router.replace("/login/");
    else if (needBusiness && !s.business) router.replace("/start/");
  }, [s.loading, s.me, s.posOnly, s.business, needBusiness, router]);
  return s;
}

export const isAdmin = (role: string) => role === "owner" || role === "admin";
