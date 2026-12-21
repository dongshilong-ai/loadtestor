import { useState } from "react";
import BarChartIcon from "@mui/icons-material/BarChart";
import { Box, Chip, Paper, Stack, ToggleButton, ToggleButtonGroup, Typography } from "@mui/material";
import type { RunStats } from "../types";
import { formatMs, formatNum, protocolLabel } from "../format";

type Protocol = "FIX" | "BIN";

function ResultTile({
  label,
  value,
  accent,
}: {
  label: string;
  value: string;
  accent: string;
}) {
  return (
    <Box
      sx={{
        p: 2,
        borderRadius: 2,
        border: "1px solid",
        borderColor: "divider",
        bgcolor: "background.paper",
        borderTop: "3px solid",
        borderTopColor: accent,
      }}
    >
      <Typography
        variant="overline"
        color="text.secondary"
        sx={{ letterSpacing: 1, lineHeight: 1.4 }}
      >
        {label}
      </Typography>
      <Typography variant="h4" fontWeight={700} sx={{ lineHeight: 1.2 }}>
        {value}
      </Typography>
    </Box>
  );
}

function PercentileRow({
  label,
  value,
  max,
  color,
}: {
  label: string;
  value: number;
  max: number;
  color: string;
}) {
  const pct = max > 0 && Number.isFinite(value) ? Math.max(2, Math.min(100, (value / max) * 100)) : 0;
  return (
    <Box
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "36px 1fr 88px", sm: "44px 1fr 96px" },
        alignItems: "center",
        gap: 1.5,
      }}
    >
      <Typography variant="body2" fontWeight={700}>
        {label}
      </Typography>
      <Box sx={{ height: 12, borderRadius: 999, bgcolor: "grey.100", overflow: "hidden" }}>
        <Box
          sx={{
            height: "100%",
            width: `${pct}%`,
            borderRadius: 999,
            background: `linear-gradient(90deg, ${color}bb, ${color})`,
          }}
        />
      </Box>
      <Typography
        variant="body2"
        align="right"
        sx={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}
      >
        {formatMs(value)}
      </Typography>
    </Box>
  );
}

export default function RunResults({
  statsByProtocol,
  protocols,
  countsByProtocol,
}: {
  statsByProtocol: Record<string, RunStats | null>;
  protocols: Protocol[];
  countsByProtocol: Record<Protocol, number>;
}) {
  const available: Protocol[] = protocols.length > 0 ? protocols : ["FIX", "BIN"];
  const [selected, setSelected] = useState<Protocol | null>(null);
  const fallback: Protocol = available.find((p) => statsByProtocol[p]) ?? available[0];
  const active: Protocol = selected && available.includes(selected) ? selected : fallback;
  const stats = statsByProtocol[active] ?? null;
  const single = available.length === 1;
  const activeCount = stats?.messages ?? countsByProtocol[active];

  const scale = stats ? (stats.p99_ms > 0 ? stats.p99_ms : stats.max_ms) : 0;

  return (
    <Paper
      elevation={2}
      sx={{ borderRadius: 2, overflow: "hidden", border: "1px solid", borderColor: "divider" }}
    >
      <Box
        sx={{
          px: 3,
          py: 1.25,
          display: "flex",
          alignItems: "center",
          gap: 1,
          flexWrap: "wrap",
          background:
            "linear-gradient(90deg, rgba(37,99,235,0.10), rgba(124,58,237,0.07))",
          borderBottom: "1px solid",
          borderColor: "divider",
        }}
      >
        <BarChartIcon color="primary" fontSize="small" />
        <Typography variant="subtitle1" fontWeight={700} sx={{ flexGrow: 1 }}>
          {single ? `${protocolLabel(active)} turnaround results` : "Turnaround results"}
        </Typography>
        {!single && (
          <ToggleButtonGroup
            exclusive
            size="small"
            value={active}
            onChange={(_event, value: Protocol | null) => {
              if (value) setSelected(value);
            }}
            aria-label="Turnaround protocol"
            sx={{
              bgcolor: "background.paper",
              borderRadius: 2,
              boxShadow: 1,
              "& .MuiToggleButton-root": {
                px: 2.5,
                py: 0.75,
                border: 0,
                borderRadius: 1.5,
                fontWeight: 700,
                fontSize: 14,
                textTransform: "none",
                color: "text.secondary",
                "&.Mui-selected": {
                  color: "#fff",
                  background: "linear-gradient(135deg, #2563eb, #7c3aed)",
                  "&:hover": { background: "linear-gradient(135deg, #1d4ed8, #6d28d9)" },
                },
              },
            }}
          >
            {available.map((p) => {
              const count = statsByProtocol[p]?.messages ?? countsByProtocol[p];
              return (
                <ToggleButton key={p} value={p}>
                  {p === "FIX" ? "FIX" : "Binary"}
                  {count > 0 ? ` · ${formatNum(count)}` : ""}
                </ToggleButton>
              );
            })}
          </ToggleButtonGroup>
        )}
        {single && activeCount > 0 && (
          <Chip size="small" label={`${formatNum(activeCount)} messages`} />
        )}
      </Box>

      <Box sx={{ p: 3 }}>
        {!stats ? (
          <Typography color="text.secondary">
            Awaiting {protocolLabel(active)} analysis — per-order turnaround results appear here after the
            capture is parsed.
          </Typography>
        ) : (
          <>
            <Typography variant="caption" color="text.secondary">
              Turnaround time
            </Typography>
            <Box
              sx={{
                display: "grid",
                gap: 2,
                mt: 1,
                gridTemplateColumns: { xs: "1fr", sm: "repeat(3, 1fr)" },
              }}
            >
              <ResultTile label="Mean" value={formatMs(stats.mean_ms)} accent="#2563eb" />
              <ResultTile label="Min" value={formatMs(stats.min_ms)} accent="#16a34a" />
              <ResultTile label="Max" value={formatMs(stats.max_ms)} accent="#ef4444" />
            </Box>

            <Typography
              variant="overline"
              color="text.secondary"
              sx={{ display: "block", mt: 3, letterSpacing: 1 }}
            >
              Percentiles
            </Typography>
            <Stack spacing={1.25} sx={{ mt: 1 }}>
              <PercentileRow label="P50" value={stats.p50_ms} max={scale} color="#2563eb" />
              <PercentileRow label="P80" value={stats.p80_ms} max={scale} color="#0891b2" />
              <PercentileRow label="P90" value={stats.p90_ms} max={scale} color="#f59e0b" />
              <PercentileRow label="P99" value={stats.p99_ms} max={scale} color="#ef4444" />
            </Stack>
          </>
        )}
      </Box>
    </Paper>
  );
}