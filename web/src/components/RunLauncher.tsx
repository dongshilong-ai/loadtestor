import { useEffect, useState, type FormEvent } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { Plan } from "../types";
import { errorMessage, useNotifier } from "../notify";
import {
  formatCountShort,
  formatDuration,
  formatNum,
  parseCountInput,
  parseEndpoints,
  protocolLabel,
  shortId,
} from "../format";

const QUICK_SIZES = ["10K", "100K", "1M", "10M", "300M"];

export default function RunLauncher({
  open,
  initialPlanId,
  onClose,
  onCreated,
}: {
  open: boolean;
  initialPlanId: string;
  onClose: () => void;
  onCreated: (runId: string) => void;
}) {
  const [plans, setPlans] = useState<Plan[]>([]);
  const [planId, setPlanId] = useState("");
  const [name, setName] = useState("");
  const [protocol, setProtocol] = useState("fix");
  const [target, setTarget] = useState("1M");
  const [workers, setWorkers] = useState("4");
  const [ratePerWorker, setRatePerWorker] = useState("500");
  const [endpoints, setEndpoints] = useState("10.0.0.1:9000");
  const [seed, setSeed] = useState("0");
  const [submitting, setSubmitting] = useState(false);
  const { notify, node } = useNotifier();

  useEffect(() => {
    if (!open) return;
    setName("");
    setProtocol("fix");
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
  }, [open, initialPlanId, notify]);

  const ratePerWorkerNum = Number(ratePerWorker);
  const rate =
    Number.isFinite(ratePerWorkerNum) && ratePerWorkerNum > 0
      ? Number(workers) * ratePerWorkerNum
      : 0;
  const targetNum = parseCountInput(target);
  const duration = rate > 0 && targetNum > 0 ? Math.ceil(targetNum / rate) : 0;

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
    const workerNum = Number(workers);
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
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <Box component="form" onSubmit={submit}>
        <DialogTitle>New execution</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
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
                required
              >
                <MenuItem value="fix">{protocolLabel("fix")}</MenuItem>
                <MenuItem value="bin">{protocolLabel("bin")}</MenuItem>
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
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={submitting || !planId}>
            {submitting ? "Launching..." : "Launch execution"}
          </Button>
        </DialogActions>
      </Box>
      {node}
    </Dialog>
  );
}