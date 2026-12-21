export function formatNum(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return "—";
  return n.toLocaleString("en-US");
}

export function formatMs(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return "—";
  return `${n.toFixed(2)} ms`;
}

export function formatDuration(seconds: number | null | undefined): string {
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds) || seconds < 0) {
    return "—";
  }
  const total = Math.round(seconds);
  if (total < 60) return `${total}s`;
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m ${secs}s`;
}

export function formatDateTime(ts: string | null | undefined): string {
  if (!ts) return "—";
  const date = new Date(ts);
  if (Number.isNaN(date.getTime())) return String(ts);
  return date.toLocaleString();
}

export function formatTime(ts: string | null | undefined): string {
  if (!ts) return "";
  const date = new Date(ts);
  if (Number.isNaN(date.getTime())) return String(ts);
  return date.toLocaleTimeString();
}

export function renderSOH(text: string): string {
  return text.replace(/\x01/g, "|");
}

export function shortId(id: string | null | undefined): string {
  return id ? id.slice(0, 8) : "";
}

export function protocolLabel(value?: string | null): string {
  if (!value) return "";
  const normalized = value.toLowerCase();
  if (normalized === "fix") return "FIX";
  if (normalized === "lme" || normalized === "bin") return "Binary";
  if (normalized === "mixed") return "Mixed";
  return value;
}

export function formatBitrate(bitsPerSecond: number | null | undefined): string {
  if (
    bitsPerSecond === null ||
    bitsPerSecond === undefined ||
    !Number.isFinite(bitsPerSecond) ||
    bitsPerSecond <= 0
  ) {
    return "0 bps";
  }
  if (bitsPerSecond >= 1e9) return `${(bitsPerSecond / 1e9).toFixed(2)} Gbps`;
  if (bitsPerSecond >= 1e6) return `${(bitsPerSecond / 1e6).toFixed(2)} Mbps`;
  if (bitsPerSecond >= 1e3) {
    return `${Number((bitsPerSecond / 1e3).toFixed(2))} kbps`;
  }
  return `${Math.round(bitsPerSecond)} bps`;
}

const BYTE_UNITS = ["B", "KB", "MB", "GB", "TB"];

export function formatBytes(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n) || n === 0) {
    return "0 B";
  }
  let value = Math.abs(n);
  let unit = 0;
  while (value >= 1024 && unit < BYTE_UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const sign = n < 0 ? "-" : "";
  return `${sign}${value.toFixed(2)} ${BYTE_UNITS[unit]}`;
}

// Compact human count, e.g. 300000000 -> "300M", 1500000 -> "1.5M", 5000 -> "5K".
export function formatCountShort(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return "—";
  const abs = Math.abs(n);
  const units: Array<[number, string]> = [
    [1e9, "B"],
    [1e6, "M"],
    [1e3, "K"],
  ];
  for (const [base, suffix] of units) {
    if (abs >= base) {
      const rounded = Math.round((n / base) * 10) / 10;
      const text = Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1);
      return `${text}${suffix}`;
    }
  }
  return String(n);
}

// Parse a count with optional k/m/b suffix and thousands separators:
// "300M", "1.5m", "250k", "300,000,000", "1 000 000".
export function parseCountInput(input: string): number {
  const cleaned = input.trim().replace(/[,\s]/g, "").toLowerCase();
  if (!cleaned) return NaN;
  const match = /^([0-9]*\.?[0-9]+)([kmb])?$/.exec(cleaned);
  if (!match) return NaN;
  const value = Number(match[1]);
  if (!Number.isFinite(value)) return NaN;
  const mult = match[2] === "b" ? 1e9 : match[2] === "m" ? 1e6 : match[2] === "k" ? 1e3 : 1;
  return Math.round(value * mult);
}

export function parseEndpoints(raw: string): string[] {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter((s) => s !== "");
}