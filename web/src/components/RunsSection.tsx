import { useEffect, useState } from "react";
import AccountTreeOutlinedIcon from "@mui/icons-material/AccountTreeOutlined";
import AddIcon from "@mui/icons-material/Add";
import PlayCircleOutlineIcon from "@mui/icons-material/PlayCircleOutline";
import RefreshIcon from "@mui/icons-material/Refresh";
import StopIcon from "@mui/icons-material/Stop";
import {
  Box,
  Button,
  Chip,
  CircularProgress,
  Divider,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { Run, RunDetail, RunEvent, RunStatus } from "../types";
import { errorMessage, type NotifyFn, useNotifier } from "../notify";
import {
  formatDateTime,
  formatDuration,
  formatNum,
  formatTime,
  protocolLabel,
} from "../format";
import SectionHeader from "./SectionHeader";
import StateChip, { levelColor } from "./StateChip";
import StatTile from "./StatTile";
import RunResults from "./RunResults";

const POLL_MS = 2000;
const POLL_STATES = new Set(["RUNNING", "PARSING"]);
const STOPPABLE_STATES = new Set(["PENDING", "RUNNING", "PARSING"]);

function shardProtocolKey(protocol?: string | null): "FIX" | "BIN" | null {
  if (!protocol) return null;
  const value = protocol.toLowerCase();
  if (value === "fix") return "FIX";
  if (value === "bin" || value === "lme") return "BIN";
  return null;
}

function durationMeta(run: Run): { value: string; caption: string } {
  if (run.finished_at && run.started_at) {
    const start = new Date(run.started_at).getTime();
    const end = new Date(run.finished_at).getTime();
    if (!Number.isNaN(start) && !Number.isNaN(end) && end >= start) {
      return { value: formatDuration((end - start) / 1000), caption: "actual" };
    }
  }
  return { value: formatDuration(run.duration_sec), caption: "estimated" };
}

function RunDetailView({
  runId,
  onOpenPlan,
  onChanged,
  notify,
}: {
  runId: string;
  onOpenPlan: (id: string) => void;
  onChanged: () => void;
  notify: NotifyFn;
}) {
  const [detail, setDetail] = useState<RunDetail | null>(null);
  const [status, setStatus] = useState<RunStatus | null>(null);
  const [events, setEvents] = useState<RunEvent[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    let timer: number | undefined;

    const tick = async () => {
      let nextState = "";
      try {
        const [nextStatus, nextDetail] = await Promise.all([
          api.getRunStatus(runId),
          api.getRun(runId),
        ]);
        if (cancelled) return;
        setStatus(nextStatus);
        setDetail(nextDetail);
        setLoading(false);
        nextState = nextStatus.state;
      } catch (err) {
        if (!cancelled) {
          setLoading(false);
          notify(errorMessage(err), "error");
          timer = window.setTimeout(tick, POLL_MS);
        }
        return;
      }

      try {
        const nextEvents = await api.listEvents(runId, 50);
        if (!cancelled) setEvents(nextEvents);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      }

      if (!cancelled && POLL_STATES.has(nextState)) {
        timer = window.setTimeout(tick, POLL_MS);
      }
    };

    setDetail(null);
    setStatus(null);
    setEvents([]);
    setLoading(true);
    void tick();

    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [runId, notify]);

  const stop = async () => {
    try {
      await api.stopRun(runId);
      const [nextStatus, nextDetail] = await Promise.all([
        api.getRunStatus(runId),
        api.getRun(runId),
      ]);
      setStatus(nextStatus);
      setDetail(nextDetail);
      notify("Execution stopped");
      onChanged();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  if (loading && !detail) {
    return (
      <Paper elevation={2} sx={{ p: 4, borderRadius: 3, display: "flex", gap: 2 }}>
        <CircularProgress size={22} />
        <Typography color="text.secondary">Loading execution...</Typography>
      </Paper>
    );
  }

  if (!detail) {
    return (
      <Paper variant="outlined" sx={{ p: 4, borderRadius: 3 }}>
        <Typography color="text.secondary">Select an execution to view details.</Typography>
      </Paper>
    );
  }

  const run = detail.run;
  const statsByProtocol = detail.stats_by_protocol ?? {
    FIX: detail.stats ?? null,
    BIN: null,
  };
  const currentState = status?.state ?? run.state;
  const duration = durationMeta(run);
  const shards = status?.shards ?? detail.shards;
  const protocols: Array<"FIX" | "BIN"> = [];
  if (run.fix_workers > 0) protocols.push("FIX");
  if (run.bin_workers > 0) protocols.push("BIN");
  if (protocols.length === 0) {
    switch ((run.protocol ?? "").toLowerCase()) {
      case "fix":
        protocols.push("FIX");
        break;
      case "bin":
        protocols.push("BIN");
        break;
      case "mixed":
        protocols.push("FIX", "BIN");
        break;
    }
  }
  for (const shard of shards) {
    const key = shardProtocolKey(shard.protocol);
    if (key && !protocols.includes(key)) protocols.push(key);
  }
  if (protocols.length === 0) protocols.push("FIX");

  const shardCounts: Record<"FIX" | "BIN", number> = { FIX: 0, BIN: 0 };
  for (const shard of shards) {
    const key = shardProtocolKey(shard.protocol);
    if (key) shardCounts[key] += shard.count;
  }
  const countsByProtocol: Record<"FIX" | "BIN", number> = {
    FIX: statsByProtocol.FIX?.messages ?? shardCounts.FIX,
    BIN: statsByProtocol.BIN?.messages ?? shardCounts.BIN,
  };

  return (
    <Paper elevation={2} sx={{ p: 3, borderRadius: 3 }}>
      <Stack direction="row" alignItems="flex-start" spacing={2} sx={{ mb: 2 }}>
        <Box sx={{ flexGrow: 1, minWidth: 0 }}>
          <Stack direction="row" alignItems="center" spacing={1.5} flexWrap="wrap" useFlexGap>
            <Typography variant="h5">{run.name}</Typography>
            <StateChip state={currentState} />
          </Stack>
          <Typography variant="caption" color="text.secondary" sx={{ fontFamily: "monospace" }}>
            {run.id}
          </Typography>
        </Box>
        <Button
          variant="outlined"
          startIcon={<AccountTreeOutlinedIcon />}
          onClick={() => onOpenPlan(run.mix_id)}
          disabled={!run.mix_id}
        >
          {run.plan_name || "Message Mix"}
        </Button>
        <Button
          variant="outlined"
          color="error"
          startIcon={<StopIcon />}
          onClick={() => void stop()}
          disabled={!STOPPABLE_STATES.has(currentState)}
        >
          Stop
        </Button>
      </Stack>

      {run.fix_workers > 0 || run.bin_workers > 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          {run.fix_workers > 0 && (
            <>
              {protocolLabel("fix")}: <strong>{run.fix_workers}</strong> ×{" "}
              <strong>{formatNum(run.fix_rate_per_worker)}</strong>/s ={" "}
              <strong>{formatNum(run.fix_workers * run.fix_rate_per_worker)}</strong>/s
            </>
          )}
          {run.fix_workers > 0 && run.bin_workers > 0 && " · "}
          {run.bin_workers > 0 && (
            <>
              {protocolLabel("bin")}: <strong>{run.bin_workers}</strong> ×{" "}
              <strong>{formatNum(run.bin_rate_per_worker)}</strong>/s ={" "}
              <strong>{formatNum(run.bin_workers * run.bin_rate_per_worker)}</strong>/s
            </>
          )}
        </Typography>
      ) : (
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          Rate: <strong>{formatNum(run.rate_per_worker)}/worker</strong> ×{" "}
          {run.worker_count} workers = <strong>{formatNum(run.target_rate)}/s</strong>
        </Typography>
      )}

      <Box
        sx={{
          display: "grid",
          gap: 2,
          gridTemplateColumns: { xs: "1fr", sm: "repeat(2, 1fr)", md: "repeat(5, 1fr)" },
          mb: 3,
        }}
      >
        <StatTile label="Start" value={formatDateTime(run.started_at)} />
        <StatTile label="End" value={formatDateTime(run.finished_at)} />
        <StatTile label="Duration" value={duration.value} caption={duration.caption} />
        <StatTile
          label="Messages"
          value={formatNum(run.target_messages)}
          caption={`scheduled ${formatNum(status?.total_messages ?? run.target_messages)}`}
        />
        <StatTile label="Workers" value={String(run.worker_count)} />
      </Box>

      <Divider sx={{ my: 2 }} />

      <Typography variant="subtitle2" fontWeight={700} sx={{ mb: 1 }}>
        Shards
      </Typography>
      <TableContainer>
      <Table size="small">
        <TableHead>
          <TableRow>
            <TableCell>id</TableCell>
            <TableCell align="right">start_index</TableCell>
            <TableCell align="right">count</TableCell>
            <TableCell align="right">rate</TableCell>
            <TableCell>protocol</TableCell>
            <TableCell>state</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {shards.map((shard) => (
            <TableRow key={shard.id}>
              <TableCell>{shard.id}</TableCell>
              <TableCell align="right">{formatNum(shard.start_index)}</TableCell>
              <TableCell align="right">{formatNum(shard.count)}</TableCell>
              <TableCell align="right">{shard.rate}</TableCell>
              <TableCell>{protocolLabel(shard.protocol ?? "fix")}</TableCell>
              <TableCell>
                <StateChip state={shard.state} />
              </TableCell>
            </TableRow>
          ))}
          {shards.length === 0 && (
            <TableRow>
              <TableCell colSpan={6}>
                <Typography color="text.secondary">No shards.</Typography>
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      </TableContainer>

      <Divider sx={{ my: 2 }} />

      <Typography variant="subtitle2" fontWeight={700} sx={{ mb: 1 }}>
        Events
      </Typography>
      {events.length === 0 ? (
        <Typography color="text.secondary">No events yet.</Typography>
      ) : (
        <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>time</TableCell>
              <TableCell>level</TableCell>
              <TableCell>message</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {events.map((event) => (
              <TableRow key={event.id}>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{formatTime(event.ts)}</TableCell>
                <TableCell>
                  <Chip size="small" label={event.level} color={levelColor(event.level)} />
                </TableCell>
                <TableCell>{event.message}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        </TableContainer>
      )}

      <Divider sx={{ my: 2 }} />

      <RunResults
        statsByProtocol={statsByProtocol}
        protocols={protocols}
        countsByProtocol={countsByProtocol}
      />
    </Paper>
  );
}

export default function RunsSection({
  selectedRunId,
  onSelectRun,
  onOpenPlan,
  onNewRun,
  refreshKey,
}: {
  selectedRunId: string;
  onSelectRun: (id: string) => void;
  onOpenPlan: (id: string) => void;
  onNewRun: () => void;
  refreshKey: number;
}) {
  const [runs, setRuns] = useState<Run[]>([]);
  const [loading, setLoading] = useState(true);
  const { notify, node } = useNotifier();

  const load = async () => {
    setLoading(true);
    try {
      setRuns(await api.listRuns());
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  return (
    <Box>
      <SectionHeader
        icon={<PlayCircleOutlineIcon />}
        title="Executions"
        subtitle="Launch executions and follow their progress and latency statistics."
        action={
          <Button variant="contained" startIcon={<AddIcon />} onClick={onNewRun}>
            New execution
          </Button>
        }
      />

      <Paper elevation={2} sx={{ borderRadius: 3, overflow: "hidden", mb: 3 }}>
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 1 }}>
          <Typography variant="subtitle1" fontWeight={700} sx={{ flexGrow: 1 }}>
            All executions
          </Typography>
          {loading && <CircularProgress size={18} />}
          <Button size="small" startIcon={<RefreshIcon />} onClick={() => void load()}>
            Refresh
          </Button>
        </Box>
<TableContainer>
        <Table size="small">
        <TableHead>
          <TableRow>
            <TableCell>Name</TableCell>
            <TableCell>Message Mix</TableCell>
              <TableCell>State</TableCell>
              <TableCell align="right">Target messages</TableCell>
              <TableCell align="right">Workers</TableCell>
              <TableCell align="right">Est. duration</TableCell>
              <TableCell>Started</TableCell>
              <TableCell align="right">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {runs.map((run) => (
              <TableRow
                key={run.id}
                hover
                selected={run.id === selectedRunId}
                onClick={() => onSelectRun(run.id)}
                tabIndex={0}
                onKeyDown={(event) => {
                  if (event.target !== event.currentTarget) return;
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    onSelectRun(run.id);
                  }
                }}
                sx={{ cursor: "pointer" }}
              >
                <TableCell sx={{ fontWeight: 600, whiteSpace: "nowrap" }}>
                  {run.name}
                </TableCell>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{run.plan_name || "—"}</TableCell>
                <TableCell>
                  <StateChip state={run.state} />
                </TableCell>
                <TableCell align="right">{formatNum(run.target_messages)}</TableCell>
                <TableCell align="right">{run.worker_count}</TableCell>
                <TableCell align="right">{formatDuration(run.duration_sec)}</TableCell>
                <TableCell sx={{ whiteSpace: "nowrap" }}>
                  {formatDateTime(run.started_at)}
                </TableCell>
                <TableCell align="right">
                  <Button
                    size="small"
                    onClick={(event) => {
                      event.stopPropagation();
                      onSelectRun(run.id);
                    }}
                  >
                    View
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {!loading && runs.length === 0 && (
              <TableRow>
                <TableCell colSpan={8}>
                  <Typography color="text.secondary">
                    No executions yet. Launch one from a message mix or with New execution.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
        </TableContainer>
      </Paper>

      {selectedRunId ? (
        <RunDetailView
          key={selectedRunId}
          runId={selectedRunId}
          onOpenPlan={onOpenPlan}
          onChanged={() => void load()}
          notify={notify}
        />
      ) : (
        <Paper variant="outlined" sx={{ p: 4, borderRadius: 3 }}>
          <Typography color="text.secondary">
            Select an execution to view its timeline, statistics, shards and events.
          </Typography>
        </Paper>
      )}

      {node}
    </Box>
  );
}