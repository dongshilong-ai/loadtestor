const UNITS = ["B", "KB", "MB", "GB", "TB"];

export function formatBytes(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n) || n === 0) {
    return "0 B";
  }
  let value = Math.abs(n);
  let unit = 0;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const sign = n < 0 ? "-" : "";
  return `${sign}${value.toFixed(2)} ${UNITS[unit]}`;
}

export function formatMessageSize(n: number | null | undefined): string {
  if (n === null || n === undefined || !Number.isFinite(n) || n <= 0) {
    return "0 B";
  }
  if (n < 1024) {
    return `${Number.isInteger(n) ? n.toString() : n.toFixed(1)} B`;
  }
  return formatBytes(n);
}

export function formatNum(n: number): string {
  return n.toLocaleString("en-US");
}

export function renderSOH(text: string): string {
  return text.replace(/\x01/g, "|");
}

export function formatTime(ts: string): string {
  if (!ts) return "";
  const date = new Date(ts);
  if (Number.isNaN(date.getTime())) return String(ts);
  return date.toLocaleTimeString();
}

export function shortId(id: string): string {
  return id ? id.slice(0, 8) : "";
}

export function parseEndpoints(raw: string): string[] {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter((s) => s !== "");
}