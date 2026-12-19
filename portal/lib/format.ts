export function rupiah(v: number, symbol = true): string {
  const s = Math.abs(Math.round(v)).toLocaleString("id-ID");
  return `${v < 0 ? "−" : ""}${symbol ? "Rp " : ""}${s}`;
}

const pad = (n: number) => String(n).padStart(2, "0");

export const hm = (iso: string) => {
  const d = new Date(iso);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
const DAYS = ["Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"];

/** "2026-12-19" -> "Sabtu, 19 Des" */
export function dayLabel(day: string): string {
  const [y, m, d] = day.split("-").map(Number);
  const dt = new Date(y, m - 1, d);
  return `${DAYS[dt.getDay()]}, ${d} ${MONTHS[m - 1]}`;
}

export const shortDate = (iso: string) => {
  const d = new Date(iso);
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

/** Business day in the browser's time zone (Indonesia-only product). */
export function today(offsetDays = 0): string {
  const d = new Date(Date.now() + offsetDays * 86400000);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function issuerLabel(i?: string): string {
  const names: Record<string, string> = {
    gopay: "GoPay", dana: "DANA", ovo: "OVO", shopeepay: "ShopeePay", "airpay shopee": "ShopeePay",
    linkaja: "LinkAja", bca: "BCA", bri: "BRI", bni: "BNI", mandiri: "Mandiri",
  };
  if (!i) return "QRIS";
  return names[i.toLowerCase()] ?? i;
}

export const methodLabel = (m: string) =>
  m === "cash" ? "Tunai" : m === "qris_static" ? "QRIS stiker" : "QRIS dinamis";

export const roleLabel = (r: string) =>
  ({ owner: "Pemilik", admin: "Admin", area_manager: "Manajer area", outlet_manager: "Manajer outlet", cashier: "Kasir" })[r] ?? r;
