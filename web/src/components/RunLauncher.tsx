import { useEffect, useState, type FormEvent } from "react";
import ArrowBackIcon from "@mui/icons-material/ArrowBack";
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  IconButton,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { api, ApiError } from "../api";
import type { ExecutionEstimate, Plan, ProtocolEstimate } from "../types";
import { errorMessage, useNotifier } from "../notify";
import {
  formatBytes,
  formatCountShort,
  formatDuration,
  formatNum,
  parseCountInput,
  parseEndpoints,
  protocolLabel,
  shortId,
} from "../format";

const QUICK_SIZES = ["10K", "100K", "1M", "10M", "300M"];

function ProtocolEstimateCard({
  label,
  estimate,
  total,
  color,
}: {
  label: string;
  estimate: ProtocolEstimate | undefined;
  total: number;
  color: string;
}) {
  const messages = estimate?.messages ?? 0;
  const share = total > 0 ? (messages / total) * 100 : 0;
  return (
    <Paper
      variant="outlined"
      sx={{ p: 2, borderRadius: 2, borderTop: "3px solid", borderTopColor: color }}
    >
      <Stack direction="row" alignItems="baseline" spacing={1} sx={{ mb: 1 }}>
        <Typography variant="subtitle2" fontWeight={700}>
          {label}
        </Typography>
        <Box sx={{ flexGrow: 1 }} />
        <Typography variant="caption" color="text.secondary">
          {share.toFixed(0)}% of messages
        </Typography>
      </Stack>
      {messages === 0 ? (
        <Typography variant="body2" color="text.secondary">
          No messages in this mix
        </Typography>
      ) : (
        <Stack spacing={0.5}>
          <Typography variant="body2">
            <strong>{formatNum(messages)}</strong> messages{" "}
            <Typography component="span" variant="caption" color="text.secondary">
              ({formatCountShort(messages)})
            </Typography>
          </Typography>
          <Typography variant="body2">
            Avg size: <strong>{(estimate?.avg_message_bytes ?? 0).toFixed(1)} B</strong>
          </Typography>
          <Typography variant="body2">
            Payload: <strong>{formatBytes(estimate?.est_payload_bytes)}</strong>
          </Typography>
          <Typography variant="body2">
            Capture: <strong>{formatBytes(estimate?.est_pcap_bytes)}</strong>
          </Typography>
        </Stack>
      )}
    </Paper>
  );
}

export default function RunLauncher({
  initialPlanId,
  onCancel,
  onCreated,
}: {
  initialPlanId: string;
  onCancel: () => void;
  onCreated: (runId: string) => void;
}) {
  const [plans, setPlans] = useState<Plan[]>([]);
  const [planId, setPlanId] = useState("");
  const [name, setName] = useState("");
  const [protocol, setProtocol] = useState("");
  const [target, setTarget] = useState("1M");
  const [workers, setWorkers] = useState("4");
  const [ratePerWorker, setRatePerWorker] = useState("500");
  const [endpoints, setEndpoints] = useState("10.0.0.1:9000");
  const [seed, setSeed] = useState("0");
  const [submitting, setSubmitting] = useState(false);
  const { notify, node } = useNotifier();

  useEffect(() => {
    setName("");
    setProtocol("");
    setTarget("1M");
    setWorkers("4");
    setRatePerWorker("500");
    setEndpoints("10.0.0.1:9000");
    setSeed("0");
    let cancelled = false;
    (async () => {
      try {
        const list = await api.listPlans();
        if (cancelled) return;
        setPlans(list);
        const preferred =
          initialPlanId && list.some((plan) => plan.id === initialPlanId)
            ? initialPlanId
            : list[0]?.id ?? "";
        setPlanId(preferred);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [initialPlanId, notify]);

  const ratePerWorkerNum = Number(ratePerWorker);
  const rate =
    Number.isFinite(ratePerWorkerNum) && ratePerWorkerNum > 0
      ? Number(workers) * ratePerWorkerNum
      : 0;
  const targetNum = parseCountInput(target);
  const duration = rate > 0 && targetNum > 0 ? Math.ceil(targetNum / rate) : 0;
  const workerNum = Number(workers);
  const seedNum = Number(seed) || 0;

  const [estimate, setEstimate] = useState<ExecutionEstimate | null>(null);
  const [estimateLoading, setEstimateLoading] = useState(false);
  const [estimateError, setEstimateError] = useState("");

  useEffect(() => {
    if (!planId || !(targetNum > 0) || !(workerNum > 0) || !(rate > 0)) {
      setEstimate(null);
      setEstimateError("");
      setEstimateLoading(false);
      return;
    }
    let cancelled = false;
    setEstimate(null);
    setEstimateError("");
    setEstimateLoading(true);
    const handle = window.setTimeout(async () => {
      try {
        const result = await api.estimateExecution({
          target_messages: targetNum,
          target_rate: rate,
          duration_sec: duration,
          worker_count: workerNum,
          seed: seedNum,
          mix_id: planId,
          protocol,
        });
        if (!cancelled) setEstimate(result);
      } catch (err) {
        if (!cancelled) {
          setEstimate(null);
          if (err instanceof ApiError && err.status === 422) {
            const label =
              protocol === "fix" ? "FIX" : protocol === "bin" ? "Binary" : "selected";
            setEstimateError(`This message mix has no ${label} messages.`);
          } else {
            setEstimateError(errorMessage(err));
          }
        }
      } finally {
        if (!cancelled) setEstimateLoading(false);
      }
    }, 350);
    return () => {
      cancelled = true;
      window.clearTimeout(handle);
    };
  }, [planId, targetNum, workerNum, rate, duration, seedNum, protocol]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const endpointList = parseEndpoints(endpoints);
    if (!planId) {
      notify("Select a message mix", "error");
      return;
    }
    if (!Number.isFinite(targetNum) || targetNum <= 0) {
      notify("Target messages must be positive (e.g. 300M, 1.5m, 250k)", "error");
      return;
    }
    if (!Number.isFinite(workerNum) || workerNum <= 0) {
      notify("Worker count must be positive", "error");
      return;
    }
    if (!Number.isFinite(ratePerWorkerNum) || ratePerWorkerNum <= 0) {
      notify("Rate per worker must be positive", "error");
      return;
    }
    if (endpointList.length === 0) {
      notify("Add at least one endpoint", "error");
      return;
    }
    setSubmitting(true);
    try {
      const result = await api.createRun({
        name: name.trim(),
        plan_id: planId,
        protocol,
        target_messages: targetNum,
        worker_count: workerNum,
        rate_per_worker: ratePerWorkerNum,
        endpoints: endpointList,
        seed: Number(seed),
      });
      const jobPart = result.job ? `, job ${result.job}` : "";
      notify(`Execution ${shortId(result.run.id)} queued${jobPart}`);
      onCreated(result.run.id);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Box sx={{ width: "100%" }}>
      <Stack direction="row" alignItems="center" spacing={1.5} sx={{ mb: 3 }}>
        <IconButton aria-label="Back" onClick={onCancel}>
          <ArrowBackIcon />
        </IconButton>
        <Box>
          <Typography variant="h5" fontWeight={700}>
            New execution
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Configure the message mix, load and protocol, then launch.
          </Typography>
        </Box>
      </Stack>
      <Paper
        elevation={2}
        sx={{ maxWidth: 960, mx: "auto", p: { xs: 2, md: 4 }, borderRadius: 3 }}
      >
        <Box component="form" onSubmit={submit}>
          <Stack spacing={2.5}>
            <TextField
              select
              label="Message Mix"
              value={planId}
              onChange={(event) => setPlanId(event.target.value)}
              size="small"
              fullWidth
              required
            >
              {plans.map((plan) => (
                <MenuItem key={plan.id} value={plan.id}>
                  {plan.name}
                </MenuItem>
              ))}
            </TextField>
            <Box
              sx={{
                display: "grid",
                gap: 2,
                gridTemplateColumns: { xs: "1fr", sm: "2fr 1fr" },
              }}
            >
              <TextField
                label="Name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                size="small"
                required
                placeholder="friday-smoke"
              />
              <TextField
                select
                label="Protocol"
                value={protocol}
                onChange={(event) => setProtocol(event.target.value)}
                size="small"
                helperText="Runs every protocol in the message mix unless filtered."
                InputLabelProps={{ shrink: true }}
                SelectProps={{
                  displayEmpty: true,
                  renderValue: (value) =>
                    value === ""
                      ? "Mixed (all)"
                      : `${protocolLabel(String(value))} only`,
                }}
              >
                <MenuItem value="">Mixed (all)</MenuItem>
                <MenuItem value="fix">{protocolLabel("fix")} only</MenuItem>
                <MenuItem value="bin">{protocolLabel("bin")} only</MenuItem>
              </TextField>
            </Box>
            <Box
              sx={{
                display: "grid",
                gap: 2,
                gridTemplateColumns: { xs: "1fr", sm: "repeat(3, 1fr)" },
              }}
            >
              <TextField
                label="Target messages"
                value={target}
                onChange={(event) => setTarget(event.target.value)}
                size="small"
                placeholder="300M, 1.5m, 250k"
                helperText={
                  targetNum > 0
                    ? `= ${formatNum(targetNum)} messages · ${formatCountShort(targetNum)}`
                    : "Use k / m / b suffixes"
                }
                required
              />
              <TextField
                label="Workers"
                type="number"
                value={workers}
                onChange={(event) => setWorkers(event.target.value)}
                size="small"
                inputProps={{ min: 1, step: 1 }}
                required
              />
              <TextField
                label="Rate per worker"
                type="number"
                value={ratePerWorker}
                onChange={(event) => setRatePerWorker(event.target.value)}
                size="small"
                inputProps={{ min: 1, step: 1 }}
                helperText="msg/s per worker"
                required
              />
            </Box>
            <Stack
              direction="row"
              spacing={1}
              alignItems="center"
              flexWrap="wrap"
              useFlexGap
              sx={{ mt: -0.5 }}
            >
              <Typography variant="caption" color="text.secondary">
                Quick sizes:
              </Typography>
              {QUICK_SIZES.map((size) => (
                <Chip
                  key={size}
                  size="small"
                  label={size}
                  variant={target === size ? "filled" : "outlined"}
                  color={target === size ? "primary" : "default"}
                  onClick={() => setTarget(size)}
                />
              ))}
            </Stack>
            <Paper variant="outlined" sx={{ borderRadius: 2, overflow: "hidden" }}>
              <Box
                sx={{
                  px: 2,
                  py: 1.5,
                  display: "flex",
                  alignItems: "center",
                  gap: 1,
                  bgcolor: "grey.50",
                  borderBottom: "1px solid",
                  borderColor: "divider",
                }}
              >
                <Typography variant="subtitle2" fontWeight={700} sx={{ flexGrow: 1 }}>
                  Traffic estimate
                </Typography>
                {estimateLoading && <CircularProgress size={16} />}
              </Box>
              <Box sx={{ p: 2 }}>
                {estimateError && (
                  <Alert severity="warning" sx={{ mb: 2 }}>
                    {estimateError}
                  </Alert>
                )}
                {estimate ? (
                  <Box
                    sx={{
                      display: "grid",
                      gap: 2,
                      gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr" },
                    }}
                  >
                    <ProtocolEstimateCard
                      label={protocolLabel("FIX")}
                      estimate={estimate.by_protocol.FIX}
                      total={estimate.total}
                      color="#2563eb"
                    />
                    <ProtocolEstimateCard
                      label={protocolLabel("BIN")}
                      estimate={estimate.by_protocol.BIN}
                      total={estimate.total}
                      color="#7c3aed"
                    />
                  </Box>
                ) : (
                  !estimateError && (
                    <Typography variant="body2" color="text.secondary">
                      {estimateLoading
                        ? "Estimating traffic..."
                        : "Select a message mix and enter valid inputs to estimate traffic."}
                    </Typography>
                  )
                )}
              </Box>
            </Paper>
            <TextField
              label="Endpoints"
              value={endpoints}
              onChange={(event) => setEndpoints(event.target.value)}
              size="small"
              fullWidth
              multiline
              minRows={2}
              placeholder="10.0.0.1:9000, 10.0.0.2:9000"
              helperText="Comma or newline separated."
              required
            />
            <TextField
              label="Seed"
              type="number"
              value={seed}
              onChange={(event) => setSeed(event.target.value)}
              size="small"
              inputProps={{ step: 1 }}
            />

            <Paper variant="outlined" sx={{ p: 2, borderRadius: 2, bgcolor: "grey.50" }}>
              {rate > 0 && targetNum > 0 ? (
                <Stack spacing={0.5}>
                  <Typography variant="body2">
                    <strong>{formatNum(rate)}</strong> msg/s target (
                    {formatNum(Number(workers))} workers × {formatNum(ratePerWorkerNum)}/worker)
                  </Typography>
                  <Typography variant="body2">
                    Estimated duration: <strong>{formatDuration(duration)}</strong> for{" "}
                    {formatNum(targetNum)} messages ({formatCountShort(targetNum)})
                  </Typography>
                </Stack>
              ) : (
                <Typography variant="body2" color="text.secondary">
                  Enter target messages, workers and rate to preview the execution.
                </Typography>
              )}
            </Paper>

            {plans.length === 0 && (
              <Alert severity="info">Create a message mix first to launch an execution.</Alert>
            )}
            <Stack direction="row" justifyContent="flex-end" spacing={1}>
              <Button variant="outlined" onClick={onCancel}>
                Cancel
              </Button>
              <Button type="submit" variant="contained" disabled={submitting || !planId}>
                {submitting ? "Launching..." : "Launch execution"}
              </Button>
            </Stack>
          </Stack>
        </Box>
      </Paper>
      {node}
    </Box>
  );
}