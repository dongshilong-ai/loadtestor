import type { Rule } from "./types";

export const ADVANCED_TYPES = ["normal", "lookup", "timestamp"] as const;
export type AdvancedType = (typeof ADVANCED_TYPES)[number];

export const ADVANCED_EXAMPLES: Record<AdvancedType, string> = {
  normal: '{"mean":0,"std":1}',
  lookup: '{"instrument":"AAPL","field":"tickSize"}',
  timestamp: '{"format":"2006-01-02T15:04:05Z07:00"}',
};

export function mechanismLabel(rule: Rule): string {
  switch (rule.type) {
    case "seq":
      return Number(rule.params?.step) < 0 ? "Decrease" : "Increase";
    case "int_range":
      return "Integer range";
    case "decimal_range":
      return "Decimal range";
    case "choice":
      return "Random from list";
    case "weighted":
      return "Weighted list";
    case "ref":
      return "Reference previous order";
    case "normal":
      return "Normal";
    case "lookup":
      return "Lookup";
    case "timestamp":
      return "Timestamp";
    default:
      return rule.type;
  }
}

export function ruleSummary(rule: Rule): string {
  const p = (rule.params ?? {}) as Record<string, unknown>;
  switch (rule.type) {
    case "seq":
      return `${p.prefix ?? ""} · start ${p.start ?? "?"} · step ${p.step ?? "?"}`;
    case "int_range":
      return `${p.min ?? "?"} .. ${p.max ?? "?"}`;
    case "decimal_range":
      return `${p.min ?? "?"} .. ${p.max ?? "?"} · ${p.decimals ?? 2} dp`;
    case "choice":
      return Array.isArray(p.values) ? p.values.join(", ") : "—";
    case "weighted": {
      const values = p.values;
      if (values && typeof values === "object") {
        return Object.entries(values as Record<string, unknown>)
          .map(([key, weight]) => `${key}:${weight}`)
          .join(", ");
      }
      return "—";
    }
    case "normal":
      return `mean ${p.mean ?? "?"} · std ${p.std ?? "?"}`;
    case "lookup":
      return `${p.instrument ?? "?"}.${p.field ?? "?"}`;
    case "timestamp":
      return typeof p.format === "string" && p.format ? p.format : "now (RFC3339)";
    case "ref": {
      const mode = p.mode === "random" ? "random prior" : "previous";
      const scope = p.template_id ? " (template-scoped)" : "";
      return `${p.ref_field ?? "ClOrdID"} · ${mode}${scope} · lookback ${p.max_lookback ?? 1000}`;
    }
    default:
      return JSON.stringify(p);
  }
}