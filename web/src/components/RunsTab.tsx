import { useEffect, useState, type FormEvent } from "react";
import {
  Box,
  Button,
  Chip,
  CircularProgress,
  MenuItem,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type {
  Mix,
  Plan,
  Run,
  RunEvent,
  RunStatus,
} from "../types";
import { errorMessage, useNotifier } from "../notify";
import {
  formatBytes,
  formatMessageSize,
  formatNum,
  formatTime,
  parseEndpoints,
  shortId,
} from "../format";

const POLL_MS = 2000;
const POLL_STATES = new Set(["RUNNING", "PARSING"]);
const STOPPABLE_STATES = new Set(["PENDING", "RUNNING", "PARSING"]);

type ChipColor = "default" | "primary" | "secondary" | "error" | "info" | "success" | "warning";

function stateColor(state: string): ChipColor {
  switch (state) {
    case "PENDING":
      return "default";
    case "RUNNING":
      return "primary";
    case "PARSING":
      return "info";
    case "FINALIZING":
      return "warning";
    case "COMPLETED":
      return "success";
    case "FAILED":
      return "error";
    case "STOPPED":
      return "secondary";
    default:
      return "default";
  }
}

function levelColor(level: string): ChipColor {
  switch (level.toUpperCase()) {
    case "ERROR":
      return "error";
    case "WARN":
    case "WARNING":
      return "warning";
    case "INFO":
      return "info";
    default:
      return "default";
  }
}

function SummaryCard({ label, value }: { label: string; value: string }) {
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Typography variant="caption" color="text.secondary">
        {label}
      </Typography>
      <Typography variant="h6">{value}</Typography>
    </Paper>
  );
}

export default function RunsTab() {
  const [mixes, setMixes] = useState<Mix[]>([]);
  const [runs, setRuns] = useState<Run[]>([]);
  const [loadingRuns, setLoadingRuns] = useState(true);
  const [selectedId, setSelectedId] = useState("");
  const [status, setStatus] = useState<RunStatus | null>(null);
  const [events, setEvents] = useState<RunEvent[]>([]);
  const { notify, node } = useNotifier();

  const [plan, setPlan] = useState<Plan | null>(null);
  const [planning, setPlanning] = useState(false);
  const [planMixId, setPlanMixId] = useState("");
  const [planRate, setPlanRate] = useState("10");
  const [planDuration, setPlanDuration] = useState("10");
  const [planWorkers, setPlanWorkers] = useState("2");
  const [planSeed, setPlanSeed] = useState("0");

  const [runName, setRunName] = useState("");
  const [runMixId, setRunMixId] = useState("");
  const [runRate, setRunRate] = useState("10");
  const [runDuration, setRunDuration] = useState("10");
  const [runWorkers, setRunWorkers] = useState("2");
  const [runEndpoints, setRunEndpoints] = useState("127.0.0.1:9000");
  const [runSeed, setRunSeed] = useState("0");
  const [launching, setLaunching] = useState(false);

  const loadRuns = async () => {
    setLoadingRuns(true);
    try {
      setRuns(await api.listRuns());
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLoadingRuns(false);
    }
  };

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const mixList = await api.listMixes();
        if (!cancelled) setMixes(mixList);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      }
    })();
    void loadRuns();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!selectedId) {
      setStatus(null);
      setEvents([]);
      return;
    }
    let cancelled = false;
    let timer: number | undefined;

    const tick = async () => {
      let nextState = "";
      try {
        const nextStatus = await api.getRunStatus(selectedId);
        if (cancelled) return;
        setStatus(nextStatus);
        nextState = nextStatus.state;
      } catch (err) {
        if (!cancelled) {
          notify(errorMessage(err), "error");
          timer = window.setTimeout(tick, POLL_MS);
        }
        return;
      }
      try {
        const nextEvents = await api.listEvents(selectedId, 50);
        if (!cancelled) setEvents(nextEvents);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      }
      if (!cancelled && POLL_STATES.has(nextState)) {
        timer = window.setTimeout(tick, POLL_MS);
      }
    };

    setStatus(null);
    setEvents([]);
    void tick();

    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [selectedId, notify]);

  const previewPlan = async (event: FormEvent) => {
    event.preventDefault();
    setPlanning(true);
    try {
      const result = await api.planRun({
        target_rate: Number(planRate),
        duration_sec: Number(planDuration),
        worker_count: Number(planWorkers),
        seed: Number(planSeed),
        ...(planMixId ? { mix_id: planMixId } : {}),
      });
      setPlan(result);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setPlanning(false);
    }
  };

  const launch = async (event: FormEvent) => {
    event.preventDefault();
    setLaunching(true);
    try {
      const result = await api.createRun({
        name: runName.trim(),
        target_rate: Number(runRate),
        duration_sec: Number(runDuration),
        worker_count: Number(runWorkers),
        endpoints: parseEndpoints(runEndpoints),
        seed: Number(runSeed),
        ...(runMixId ? { mix_id: runMixId } : {}),
      });
      const jobPart = result.job ? `, job ${result.job}` : "";
      notify(
        `Run ${shortId(result.run.id)} (${result.run.id}) state ${result.run.state}${jobPart}`,
      );
      setRunName("");
      await loadRuns();
      setSelectedId(result.run.id);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLaunching(false);
    }
  };

  const stop = async () => {
    if (!selectedId) return;
    try {
      await api.stopRun(selectedId);
      const nextStatus = await api.getRunStatus(selectedId);
      setStatus(nextStatus);
      await loadRuns();
      notify("Run stopped");
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  const stoppable = status !== null && STOPPABLE_STATES.has(status.state);

  return (
    <Stack spacing={3}>
      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="h6" gutterBottom>
          Plan preview
        </Typography>
        <Box component="form" onSubmit={previewPlan}>
          <Box
            sx={{
              display: "grid",
              gap: 2,
              gridTemplateColumns: {
                xs: "1fr",
                sm: "repeat(2, 1fr)",
                md: "repeat(5, 1fr)",
              },
            }}
          >
            <TextField
              select
              label="Mix"
              value={planMixId}
              onChange={(event) => setPlanMixId(event.target.value)}
              size="small"
            >
              <MenuItem value="">None (no mix)</MenuItem>
              {mixes.map((mix) => (
                <MenuItem key={mix.id} value={mix.id}>
                  {mix.name}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              label="Target rate"
              type="number"
              value={planRate}
              onChange={(event) => setPlanRate(event.target.value)}
              size="small"
              inputProps={{ min: 0, step: "any" }}
              required
            />
            <TextField
              label="Duration (sec)"
              type="number"
              value={planDuration}
              onChange={(event) => setPlanDuration(event.target.value)}
              size="small"
              inputProps={{ min: 1, step: 1 }}
              required
            />
            <TextField
              label="Workers"
              type="number"
              value={planWorkers}
              onChange={(event) => setPlanWorkers(event.target.value)}
              size="small"
              inputProps={{ min: 1, step: 1 }}
              required
            />
            <TextField
              label="Seed"
              type="number"
              value={planSeed}
              onChange={(event) => setPlanSeed(event.target.value)}
              size="small"
              inputProps={{ step: 1 }}
            />
          </Box>
          <Box sx={{ mt: 2 }}>
            <Button type="submit" variant="contained" disabled={planning}>
              {planning ? "Planning..." : "Preview plan"}
            </Button>
          </Box>
        </Box>

        {plan && (
          <Box sx={{ mt: 3 }}>
            <Box
              sx={{
                display: "grid",
                gap: 2,
                gridTemplateColumns: {
                  xs: "1fr",
                  sm: "repeat(2, 1fr)",
                  md: "repeat(4, 1fr)",
                },
              }}
            >
              <SummaryCard label="Total messages" value={formatNum(plan.total)} />
              <SummaryCard
                label="Avg message size"
                value={formatMessageSize(plan.avg_message_bytes)}
              />
              <SummaryCard
                label="Payload volume"
                value={formatBytes(plan.est_payload_bytes)}
              />
              <SummaryCard
                label="Est. capture volume"
                value={formatBytes(plan.est_pcap_bytes)}
              />
            </Box>
            {!planMixId && (
              <Typography variant="caption" color="text.secondary">
                Select a mix to estimate payload and capture volume.
              </Typography>
            )}
            <Typography variant="subtitle2" sx={{ mt: 2, mb: 1 }}>
              Shards ({plan.worker_count} workers)
            </Typography>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>id</TableCell>
                  <TableCell>start_index</TableCell>
                  <TableCell>count</TableCell>
                  <TableCell>rate</TableCell>
                  <TableCell>seed</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {(plan.shards ?? []).map((shard) => (
                  <TableRow key={shard.id}>
                    <TableCell>{shard.id}</TableCell>
                    <TableCell>{formatNum(shard.start_index)}</TableCell>
                    <TableCell>{formatNum(shard.count)}</TableCell>
                    <TableCell>{shard.rate}</TableCell>
                    <TableCell>{shard.seed}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Box>
        )}
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="h6" gutterBottom>
          Launch run
        </Typography>
        <Box component="form" onSubmit={launch}>
          <Box
            sx={{
              display: "grid",
              gap: 2,
              gridTemplateColumns: {
                xs: "1fr",
                sm: "repeat(2, 1fr)",
                md: "repeat(3, 1fr)",
              },
            }}
          >
            <TextField
              label="Name"
              value={runName}
              onChange={(event) => setRunName(event.target.value)}
              size="small"
              placeholder="smoke-1"
              required
            />
            <TextField
              select
              label="Mix"
              value={runMixId}
              onChange={(event) => setRunMixId(event.target.value)}
              size="small"
            >
              <MenuItem value="">None (no mix)</MenuItem>
              {mixes.map((mix) => (
                <MenuItem key={mix.id} value={mix.id}>
                  {mix.name}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              label="Target rate"
              type="number"
              value={runRate}
              onChange={(event) => setRunRate(event.target.value)}
              size="small"
              inputProps={{ min: 0, step: "any" }}
              required
            />
            <TextField
              label="Duration (sec)"
              type="number"
              value={runDuration}
              onChange={(event) => setRunDuration(event.target.value)}
              size="small"
              inputProps={{ min: 1, step: 1 }}
              required
            />
            <TextField
              label="Workers"
              type="number"
              value={runWorkers}
              onChange={(event) => setRunWorkers(event.target.value)}
              size="small"
              inputProps={{ min: 1, step: 1 }}
              required
            />
            <TextField
              label="Seed"
              type="number"
              value={runSeed}
              onChange={(event) => setRunSeed(event.target.value)}
              size="small"
              inputProps={{ step: 1 }}
            />
          </Box>
          <TextField
            label="Endpoints"
            value={runEndpoints}
            onChange={(event) => setRunEndpoints(event.target.value)}
            fullWidth
            multiline
            minRows={2}
            size="small"
            placeholder="127.0.0.1:9000, 127.0.0.1:9001"
            helperText="Comma or newline separated."
            required
            sx={{ mt: 2 }}
          />
          <Box sx={{ mt: 2 }}>
            <Button type="submit" variant="contained" disabled={launching}>
              {launching ? "Launching..." : "Launch run"}
            </Button>
          </Box>
        </Box>
      </Paper>

      <Paper variant="outlined">
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 2 }}>
          <Typography variant="h6" sx={{ flexGrow: 1 }}>
            Runs
          </Typography>
          {loadingRuns && <CircularProgress size={22} />}
          <Button size="small" onClick={() => void loadRuns()}>
            Refresh
          </Button>
        </Box>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>ID</TableCell>
              <TableCell>Name</TableCell>
              <TableCell>State</TableCell>
              <TableCell>Rate</TableCell>
              <TableCell>Duration</TableCell>
              <TableCell>Workers</TableCell>
              <TableCell>Seed</TableCell>
              <TableCell align="right">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {runs.map((run) => (
              <TableRow
                key={run.id}
                hover
                selected={run.id === selectedId}
                onClick={() => setSelectedId(run.id)}
                onKeyDown={(event) => {
                  if (event.target !== event.currentTarget) return;
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    setSelectedId(run.id);
                  }
                }}
                tabIndex={0}
                sx={{ cursor: "pointer" }}
              >
                <TableCell sx={{ fontFamily: "monospace" }}>{shortId(run.id)}</TableCell>
                <TableCell>{run.name}</TableCell>
                <TableCell>
                  <Chip size="small" label={run.state} color={stateColor(run.state)} />
                </TableCell>
                <TableCell>{run.target_rate}</TableCell>
                <TableCell>{run.duration_sec}</TableCell>
                <TableCell>{run.worker_count}</TableCell>
                <TableCell>{run.seed}</TableCell>
                <TableCell align="right">
                  <Button
                    size="small"
                    onClick={(event) => {
                      event.stopPropagation();
                      setSelectedId(run.id);
                    }}
                  >
                    View
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {!loadingRuns && runs.length === 0 && (
              <TableRow>
                <TableCell colSpan={8}>
                  <Typography color="text.secondary">No runs yet.</Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Stack direction="row" alignItems="center" spacing={2} sx={{ mb: 2 }}>
          <Typography variant="h6" sx={{ flexGrow: 1 }}>
            Run status
          </Typography>
          <Button
            variant="outlined"
            color="error"
            onClick={() => void stop()}
            disabled={!stoppable}
          >
            Stop
          </Button>
        </Stack>

        {!selectedId && (
          <Typography color="text.secondary">Select a run to view its status.</Typography>
        )}

        {selectedId && !status && <CircularProgress size={22} />}

        {status && (
          <Stack spacing={2}>
            <Stack direction="row" alignItems="center" spacing={2}>
              <Chip label={status.state} color={stateColor(status.state)} />
              <Typography variant="body2">
                Total messages: <strong>{formatNum(status.total_messages)}</strong>
              </Typography>
            </Stack>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>id</TableCell>
                  <TableCell>start_index</TableCell>
                  <TableCell>count</TableCell>
                  <TableCell>rate</TableCell>
                  <TableCell>state</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {(status.shards ?? []).map((shard) => (
                  <TableRow key={shard.id}>
                    <TableCell>{shard.id}</TableCell>
                    <TableCell>{formatNum(shard.start_index)}</TableCell>
                    <TableCell>{formatNum(shard.count)}</TableCell>
                    <TableCell>{shard.rate}</TableCell>
                    <TableCell>
                      <Chip size="small" label={shard.state} color={stateColor(shard.state)} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>

            <Typography variant="subtitle2">Events</Typography>
            {events.length === 0 ? (
              <Typography color="text.secondary">no events yet</Typography>
            ) : (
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
                      <TableCell sx={{ whiteSpace: "nowrap" }}>
                        {formatTime(event.ts)}
                      </TableCell>
                      <TableCell>
                        <Chip
                          size="small"
                          label={event.level}
                          color={levelColor(event.level)}
                        />
                      </TableCell>
                      <TableCell>{event.message}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </Stack>
        )}
      </Paper>

      {node}
    </Stack>
  );
}