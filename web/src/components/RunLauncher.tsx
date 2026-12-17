import { useEffect, useState, type FormEvent } from "react";
import {
  Alert,
  Box,
  Button,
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
import { formatDuration, formatNum, parseEndpoints, shortId } from "../format";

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
  const [target, setTarget] = useState("100000");
  const [workers, setWorkers] = useState("4");
  const [endpoints, setEndpoints] = useState("10.0.0.1:9000");
  const [seed, setSeed] = useState("0");
  const [submitting, setSubmitting] = useState(false);
  const { notify, node } = useNotifier();

  useEffect(() => {
    if (!open) return;
    setName("");
    setTarget("100000");
    setWorkers("4");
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

  const selectedPlan = plans.find((plan) => plan.id === planId);
  const rate = selectedPlan
    ? Number(workers) * selectedPlan.rate_per_worker
    : 0;
  const targetNum = Number(target);
  const duration = rate > 0 && targetNum > 0 ? Math.ceil(targetNum / rate) : 0;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const endpointList = parseEndpoints(endpoints);
    if (!planId) {
      notify("Select a plan", "error");
      return;
    }
    if (!Number.isFinite(targetNum) || targetNum <= 0) {
      notify("Target messages must be positive", "error");
      return;
    }
    const workerNum = Number(workers);
    if (!Number.isFinite(workerNum) || workerNum <= 0) {
      notify("Worker count must be positive", "error");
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
        target_messages: targetNum,
        worker_count: workerNum,
        endpoints: endpointList,
        seed: Number(seed),
      });
      const jobPart = result.job ? `, job ${result.job}` : "";
      notify(`Run ${shortId(result.run.id)} queued${jobPart}`);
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
        <DialogTitle>New run</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField
              select
              label="Plan"
              value={planId}
              onChange={(event) => setPlanId(event.target.value)}
              size="small"
              fullWidth
              required
            >
              {plans.map((plan) => (
                <MenuItem key={plan.id} value={plan.id}>
                  {plan.name} ({plan.rate_per_worker} msg/s/worker)
                </MenuItem>
              ))}
            </TextField>
            <TextField
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              size="small"
              fullWidth
              required
              placeholder="friday-smoke"
            />
            <Box
              sx={{
                display: "grid",
                gap: 2,
                gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr" },
              }}
            >
              <TextField
                label="Target messages"
                type="number"
                value={target}
                onChange={(event) => setTarget(event.target.value)}
                size="small"
                inputProps={{ min: 1, step: 1 }}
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
            </Box>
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
              {selectedPlan ? (
                <Stack spacing={0.5}>
                  <Typography variant="body2">
                    <strong>{formatNum(rate)}</strong> msg/s target rate (
                    {formatNum(Number(workers))} workers × {selectedPlan.rate_per_worker}/worker)
                  </Typography>
                  <Typography variant="body2">
                    Estimated duration: <strong>{formatDuration(duration)}</strong> for{" "}
                    {formatNum(targetNum)} messages
                  </Typography>
                </Stack>
              ) : (
                <Typography variant="body2" color="text.secondary">
                  Select a plan to preview the rate and duration.
                </Typography>
              )}
            </Paper>

            {plans.length === 0 && (
              <Alert severity="info">Create a plan first to launch a run.</Alert>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={submitting || !planId}>
            {submitting ? "Launching..." : "Launch run"}
          </Button>
        </DialogActions>
      </Box>
      {node}
    </Dialog>
  );
}