import {
  Fragment,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import ArrowBackIcon from "@mui/icons-material/ArrowBack";
import MemoryOutlinedIcon from "@mui/icons-material/MemoryOutlined";
import NetworkCheckOutlinedIcon from "@mui/icons-material/NetworkCheckOutlined";
import StorageOutlinedIcon from "@mui/icons-material/StorageOutlined";
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  CircularProgress,
  Divider,
  IconButton,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { api, ApiError } from "../api";
import type {
  ExecutionEstimate,
  Plan,
  ProtocolEstimate,
  Run,
  Template,
  WorkerUser,
} from "../types";
import { errorMessage, useNotifier } from "../notify";
import {
  formatBitrate,
  formatBytes,
  formatCountShort,
  formatDuration,
  formatNum,
  parseCountInput,
  protocolLabel,
  shortId,
} from "../format";
import type { ChipColor } from "./StateChip";

const QUICK_SIZES = ["10K", "100K", "1M", "10M", "300M"];

type Proto = "fix" | "bin";

interface EndpointTraffic {
  endpoint: string;
  users: Array<{ id: string; name: string; protocol: Proto }>;
  totalRate: number;
  fixUsers: number;
  binUsers: number;
  fixRate: number;
  binRate: number;
  totalBits: number | null;
  totalMessages: number | null;
}

function normalizeProtocol(value?: string | null): Proto | null {
  if (!value) return null;
  const normalized = value.toLowerCase();
  if (normalized === "fix") return "fix";
  if (normalized === "lme" || normalized === "bin") return "bin";
  return null;
}

function randomSeed(): number {
  return Math.floor(100000000 + Math.random() * 900000000);
}

function pickRandom<T>(items: T[], count: number): T[] {
  const copy = [...items];
  for (let i = copy.length - 1; i > 0; i -= 1) {
    const j = Math.floor(Math.random() * (i + 1));
    [copy[i], copy[j]] = [copy[j], copy[i]];
  }
  return copy.slice(0, Math.max(0, Math.min(count, copy.length)));
}

function userStatus(user: WorkerUser): { label: string; color: ChipColor } {
  if (!user.enabled) return { label: "Disabled", color: "default" };
  if (user.in_use_by) return { label: `In use by ${user.in_use_by}`, color: "warning" };
  if (user.status === "AVAILABLE") return { label: "Available", color: "success" };
  return { label: user.status || "Unknown", color: "default" };
}

function isAvailable(user: WorkerUser): boolean {
  return user.enabled && !user.in_use_by && user.status === "AVAILABLE";
}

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

function ResourceCard({
  icon,
  label,
  value,
  breakdown,
  caption,
}: {
  icon: ReactNode;
  label: string;
  value: string;
  breakdown: string;
  caption?: string;
}) {
  return (
    <Paper variant="outlined" sx={{ p: 2, borderRadius: 2, height: "100%" }}>
      <Stack
        direction="row"
        alignItems="center"
        spacing={1}
        sx={{ color: "text.secondary", mb: 1 }}
      >
        {icon}
        <Typography
          variant="caption"
          sx={{
            fontSize: 11,
            fontWeight: 700,
            letterSpacing: "0.08em",
            textTransform: "uppercase",
          }}
        >
          {label}
        </Typography>
      </Stack>
      <Typography
        variant="h5"
        fontWeight={700}
        sx={{ fontVariantNumeric: "tabular-nums" }}
      >
        {value}
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
        {breakdown}
      </Typography>
      {caption && (
        <Typography
          variant="caption"
          color="text.secondary"
          sx={{ display: "block", mt: 0.5 }}
        >
          {caption}
        </Typography>
      )}
    </Paper>
  );
}

function UserPane({
  label,
  color,
  active,
  required,
  selectedIds,
  users,
  warning,
  onToggle,
}: {
  label: string;
  color: string;
  active: boolean;
  required: number;
  selectedIds: string[];
  users: WorkerUser[];
  warning: string;
  onToggle: (id: string) => void;
}) {
  return (
    <Paper
      variant="outlined"
      sx={{ borderRadius: 2, borderTop: "3px solid", borderTopColor: color, overflow: "hidden" }}
    >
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
          {label} users
        </Typography>
        {active && (
          <Chip
            size="small"
            label={`${selectedIds.length} selected · ${required} required`}
            color={selectedIds.length >= required ? "success" : "warning"}
          />
        )}
      </Box>
      <Box sx={{ p: 2 }}>
        {!active ? (
          <Typography variant="body2" color="text.secondary">
            No {label} workers for this execution.
          </Typography>
        ) : users.length === 0 ? (
          <Typography variant="body2" color="text.secondary">
            No {label} users available.
          </Typography>
        ) : (
          <>
            {warning && (
              <Alert severity="warning" sx={{ mb: 1.5 }}>
                {warning}
              </Alert>
            )}
            <Box
              sx={{
                maxHeight: 260,
                overflowY: "auto",
                border: "1px solid",
                borderColor: "divider",
                borderRadius: 1,
              }}
            >
              {users.map((user) => {
                const status = userStatus(user);
                return (
                  <Box
                    key={user.id}
                    sx={{
                      display: "flex",
                      alignItems: "center",
                      gap: 1,
                      px: 1,
                      py: 0.75,
                      borderBottom: "1px solid",
                      borderColor: "divider",
                      "&:last-of-type": { borderBottom: 0 },
                    }}
                  >
                    <Checkbox
                      size="small"
                      checked={selectedIds.includes(user.id)}
                      onChange={() => onToggle(user.id)}
                      inputProps={{ "aria-label": user.name }}
                      disabled={
                        !selectedIds.includes(user.id) &&
                        selectedIds.length >= required
                      }
                    />
                    <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                      <Typography variant="body2" fontWeight={600} noWrap>
                        {user.name}
                      </Typography>
                      <Typography
                        variant="caption"
                        color="text.secondary"
                        sx={{ fontFamily: "monospace", display: "block" }}
                        noWrap
                      >
                        {user.endpoint}
                      </Typography>
                    </Box>
                    <Chip size="small" label={status.label} color={status.color} />
                  </Box>
                );
              })}
            </Box>
          </>
        )}
      </Box>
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
  const { notify, node } = useNotifier();

  const [plans, setPlans] = useState<Plan[]>([]);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [users, setUsers] = useState<WorkerUser[]>([]);
  const [previousRuns, setPreviousRuns] = useState<Run[]>([]);
  const [loading, setLoading] = useState(true);

  const [planId, setPlanId] = useState("");
  const [name, setName] = useState("");
  const [protocol, setProtocol] = useState("mixed");
  const [target, setTarget] = useState("1M");
  const [fixWorkers, setFixWorkers] = useState("2");
  const [binWorkers, setBinWorkers] = useState("2");
  const [fixRate, setFixRate] = useState("500");
  const [binRate, setBinRate] = useState("500");
  const [fixUserIds, setFixUserIds] = useState<string[]>([]);
  const [binUserIds, setBinUserIds] = useState<string[]>([]);
  const [seed, setSeed] = useState(() => String(randomSeed()));
  const [submitting, setSubmitting] = useState(false);

  const [estimate, setEstimate] = useState<ExecutionEstimate | null>(null);
  const [estimateLoading, setEstimateLoading] = useState(false);
  const [estimateError, setEstimateError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setName("");
    setProtocol("mixed");
    setTarget("1M");
    setFixWorkers("2");
    setBinWorkers("2");
    setFixRate("500");
    setBinRate("500");
    setFixUserIds([]);
    setBinUserIds([]);
    setSeed(String(randomSeed()));

    (async () => {
      try {
        const [planList, templateList, userList, runList] = await Promise.all([
          api.listPlans(),
          api.listTemplates(),
          api.listUsers(),
          api.listRuns(),
        ]);
        if (cancelled) return;
        setPlans(planList);
        setTemplates(templateList);
        setUsers(userList);
        setPreviousRuns(runList);
        const preferred =
          initialPlanId && planList.some((plan) => plan.id === initialPlanId)
            ? initialPlanId
            : planList[0]?.id ?? "";
        setPlanId(preferred);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [initialPlanId, notify]);

  const selectedPlan = plans.find((plan) => plan.id === planId);

  const mixProtocols = useMemo(() => {
    const protocols = new Set<Proto>();
    if (!selectedPlan) return protocols;
    for (const item of selectedPlan.items) {
      if (item.weight <= 0) continue;
      const template = templates.find((entry) => entry.id === item.template_id);
      const normalized = normalizeProtocol(template?.protocol);
      if (normalized) protocols.add(normalized);
    }
    return protocols;
  }, [selectedPlan, templates]);

  const fixActive = mixProtocols.has("fix") && (protocol === "mixed" || protocol === "fix");
  const binActive = mixProtocols.has("bin") && (protocol === "mixed" || protocol === "bin");

  useEffect(() => {
    setFixWorkers((current) =>
      fixActive ? (Number(current) > 0 ? current : "2") : "0",
    );
    setFixRate((current) => (fixActive ? (Number(current) > 0 ? current : "500") : "0"));
    if (!fixActive) setFixUserIds([]);
    setBinWorkers((current) =>
      binActive ? (Number(current) > 0 ? current : "2") : "0",
    );
    setBinRate((current) => (binActive ? (Number(current) > 0 ? current : "500") : "0"));
    if (!binActive) setBinUserIds([]);
  }, [fixActive, binActive]);

  const targetNum = parseCountInput(target);
  const seedNum = Number(seed);
  const seedValid =
    seed.trim() !== "" && Number.isFinite(seedNum) && Number.isInteger(seedNum);

  const fixWorkersValue =
    fixActive && Number.isFinite(Number(fixWorkers)) ? Number(fixWorkers) : 0;
  const binWorkersValue =
    binActive && Number.isFinite(Number(binWorkers)) ? Number(binWorkers) : 0;
  const fixRateValue = fixActive && Number.isFinite(Number(fixRate)) ? Number(fixRate) : 0;
  const binRateValue = binActive && Number.isFinite(Number(binRate)) ? Number(binRate) : 0;

  const workerNum =
    (fixWorkersValue > 0 ? fixWorkersValue : 0) +
    (binWorkersValue > 0 ? binWorkersValue : 0);
  const totalRate =
    (fixWorkersValue > 0 && fixRateValue > 0 ? fixWorkersValue * fixRateValue : 0) +
    (binWorkersValue > 0 && binRateValue > 0 ? binWorkersValue * binRateValue : 0);
  const duration = totalRate > 0 && targetNum > 0 ? Math.ceil(targetNum / totalRate) : 0;

  useEffect(() => {
    if (!planId || !(targetNum > 0) || !(workerNum > 0) || !(totalRate > 0)) {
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
          target_rate: totalRate,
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
  }, [planId, targetNum, workerNum, totalRate, duration, seedNum, protocol]);

  const resources = useMemo(() => {
    const totalWorkers =
      (fixWorkersValue > 0 ? fixWorkersValue : 0) +
      (binWorkersValue > 0 ? binWorkersValue : 0);
    if (!estimate) {
      return {
        ready: false,
        workers: totalWorkers,
        cpu: 0,
        captureBytes: 0,
        parsedBytes: 0,
        totalStorageBytes: 0,
        fixBits: 0,
        binBits: 0,
        totalBits: 0,
      };
    }
    const fix = estimate.by_protocol.FIX;
    const bin = estimate.by_protocol.BIN;
    const captureBytes = (fix?.est_pcap_bytes ?? 0) + (bin?.est_pcap_bytes ?? 0);
    const messages = (fix?.messages ?? 0) + (bin?.messages ?? 0);
    const parsedBytes = messages * 60;
    const fixBits =
      fixActive && fixWorkersValue > 0 && fixRateValue > 0
        ? fixWorkersValue * fixRateValue * ((fix?.avg_message_bytes ?? 0) + 54) * 8
        : 0;
    const binBits =
      binActive && binWorkersValue > 0 && binRateValue > 0
        ? binWorkersValue * binRateValue * ((bin?.avg_message_bytes ?? 0) + 54) * 8
        : 0;
    return {
      ready: true,
      workers: totalWorkers,
      cpu: totalWorkers * 0.75,
      captureBytes,
      parsedBytes,
      totalStorageBytes: captureBytes + parsedBytes,
      fixBits,
      binBits,
      totalBits: fixBits + binBits,
    };
  }, [
    estimate,
    fixActive,
    binActive,
    fixWorkersValue,
    binWorkersValue,
    fixRateValue,
    binRateValue,
  ]);

  const fixUsers = useMemo(
    () => users.filter((user) => user.enabled && normalizeProtocol(user.protocol) === "fix"),
    [users],
  );
  const binUsers = useMemo(
    () => users.filter((user) => user.enabled && normalizeProtocol(user.protocol) === "bin"),
    [users],
  );

  const requiredFix = fixActive ? Math.max(0, Math.floor(fixWorkersValue)) : 0;
  const requiredBin = binActive ? Math.max(0, Math.floor(binWorkersValue)) : 0;

  useEffect(() => {
    setFixUserIds((current) =>
      current.length > requiredFix ? current.slice(0, requiredFix) : current,
    );
  }, [requiredFix]);

  useEffect(() => {
    setBinUserIds((current) =>
      current.length > requiredBin ? current.slice(0, requiredBin) : current,
    );
  }, [requiredBin]);

  const availableFix = fixUsers.filter(isAvailable);
  const availableBin = binUsers.filter(isAvailable);

  const fixWarning =
    fixActive && fixUserIds.length < requiredFix
      ? availableFix.length < requiredFix
        ? `Only ${availableFix.length} FIX users available; ${requiredFix} required.`
        : `Select at least ${requiredFix} FIX users (${fixUserIds.length} selected).`
      : "";
  const binWarning =
    binActive && binUserIds.length < requiredBin
      ? availableBin.length < requiredBin
        ? `Only ${availableBin.length} Binary users available; ${requiredBin} required.`
        : `Select at least ${requiredBin} Binary users (${binUserIds.length} selected).`
      : "";

  const endpointTraffic = useMemo<EndpointTraffic[]>(() => {
    const userById = new Map(users.map((user) => [user.id, user]));
    type Assigned = {
      user: WorkerUser;
      protocol: Proto;
      ratePerWorker: number;
      avg: number | undefined;
      scheduled: number | null;
    };
    const assigned: Assigned[] = [];

    const collect = (
      ids: string[],
      proto: Proto,
      required: number,
      ratePerWorker: number,
      protocolEstimate: ProtocolEstimate | undefined,
    ) => {
      const effective = ids.slice(0, required);
      const count = protocolEstimate?.messages ?? null;
      effective.forEach((id, index) => {
        const user = userById.get(id);
        if (!user) return;
        let scheduled: number | null = null;
        if (count !== null && required > 0) {
          const base = Math.floor(count / required);
          const remainder = count % required;
          scheduled = base + (index < remainder ? 1 : 0);
        }
        assigned.push({
          user,
          protocol: proto,
          ratePerWorker,
          avg: protocolEstimate?.avg_message_bytes,
          scheduled,
        });
      });
    };

    if (fixActive) {
      collect(fixUserIds, "fix", requiredFix, fixRateValue, estimate?.by_protocol.FIX);
    }
    if (binActive) {
      collect(binUserIds, "bin", requiredBin, binRateValue, estimate?.by_protocol.BIN);
    }

    const grouped = new Map<string, EndpointTraffic>();
    for (const item of assigned) {
      const endpoint = item.user.endpoint;
      let group = grouped.get(endpoint);
      if (!group) {
        group = {
          endpoint,
          users: [],
          totalRate: 0,
          fixUsers: 0,
          binUsers: 0,
          fixRate: 0,
          binRate: 0,
          totalBits: null,
          totalMessages: null,
        };
        grouped.set(endpoint, group);
      }
      group.users.push({
        id: item.user.id,
        name: item.user.name,
        protocol: item.protocol,
      });
      group.totalRate += item.ratePerWorker;
      if (item.protocol === "fix") {
        group.fixUsers += 1;
        group.fixRate += item.ratePerWorker;
      } else {
        group.binUsers += 1;
        group.binRate += item.ratePerWorker;
      }
      if (item.scheduled !== null) {
        group.totalMessages = (group.totalMessages ?? 0) + item.scheduled;
      }
      if (item.avg !== undefined) {
        group.totalBits =
          (group.totalBits ?? 0) + item.ratePerWorker * (item.avg + 54) * 8;
      }
    }

    return Array.from(grouped.values()).sort((a, b) =>
      a.endpoint.localeCompare(b.endpoint),
    );
  }, [
    users,
    fixActive,
    binActive,
    fixUserIds,
    binUserIds,
    requiredFix,
    requiredBin,
    fixRateValue,
    binRateValue,
    estimate,
  ]);

  const derivedEndpoints = useMemo(
    () => endpointTraffic.map((group) => group.endpoint),
    [endpointTraffic],
  );

  const previousSeeds = useMemo(() => {
    const seen = new Set<number>();
    const out: Run[] = [];
    for (const run of previousRuns) {
      if (seen.has(run.seed)) continue;
      seen.add(run.seed);
      out.push(run);
      if (out.length >= 25) break;
    }
    return out;
  }, [previousRuns]);

  const fixConfigValid =
    !fixActive ||
    (Number.isInteger(fixWorkersValue) && fixWorkersValue > 0 && fixRateValue > 0);
  const binConfigValid =
    !binActive ||
    (Number.isInteger(binWorkersValue) && binWorkersValue > 0 && binRateValue > 0);
  const fixUsersValid =
    !fixActive || (fixConfigValid && fixUserIds.length === requiredFix);
  const binUsersValid =
    !binActive || (binConfigValid && binUserIds.length === requiredBin);

  const canLaunch =
    !loading &&
    planId !== "" &&
    name.trim() !== "" &&
    targetNum > 0 &&
    (fixActive || binActive) &&
    fixConfigValid &&
    binConfigValid &&
    fixUsersValid &&
    binUsersValid &&
    derivedEndpoints.length > 0 &&
    seedValid;

  const missingFilterMessage =
    planId !== "" && mixProtocols.size > 0 && !fixActive && !binActive
      ? protocol === "fix"
        ? "This message mix has no FIX messages."
        : protocol === "bin"
          ? "This message mix has no Binary messages."
          : "This message mix has no messages."
      : "";

  const toggleUser = (proto: Proto, id: string) => {
    const limit = proto === "fix" ? requiredFix : requiredBin;
    const setter = proto === "fix" ? setFixUserIds : setBinUserIds;
    setter((current) => {
      if (current.includes(id)) {
        return current.filter((entry) => entry !== id);
      }
      if (limit <= 0 || current.length >= limit) {
        return current;
      }
      return [...current, id];
    });
  };

  const randomSelect = () => {
    if (fixActive) {
      setFixUserIds(pickRandom(availableFix, requiredFix).map((user) => user.id));
    }
    if (binActive) {
      setBinUserIds(pickRandom(availableBin, requiredBin).map((user) => user.id));
    }
  };

  const canRandomSelect = (fixActive && requiredFix > 0) || (binActive && requiredBin > 0);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canLaunch) {
      notify("Complete the required execution settings before launching", "error");
      return;
    }
    setSubmitting(true);
    try {
      const result = await api.createRun({
        name: name.trim(),
        plan_id: planId,
        protocol,
        target_messages: targetNum,
        worker_count: fixWorkersValue + binWorkersValue,
        rate_per_worker: 0,
        fix_workers: fixActive ? fixWorkersValue : 0,
        bin_workers: binActive ? binWorkersValue : 0,
        fix_rate_per_worker: fixActive ? fixRateValue : 0,
        bin_rate_per_worker: binActive ? binRateValue : 0,
        fix_user_ids: fixActive ? fixUserIds : [],
        bin_user_ids: binActive ? binUserIds : [],
        endpoints: derivedEndpoints,
        seed: seedNum,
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
          <Stack direction="row" alignItems="center" spacing={1}>
            <Typography variant="h5" fontWeight={700}>
              New execution
            </Typography>
            {loading && <CircularProgress size={18} />}
          </Stack>
          <Typography variant="body2" color="text.secondary">
            Configure per-protocol load, select users and choose a deterministic seed.
          </Typography>
        </Box>
      </Stack>

      <Paper
        elevation={2}
        sx={{ maxWidth: 960, mx: "auto", p: { xs: 2, md: 4 }, borderRadius: 3 }}
      >
        <Box component="form" onSubmit={submit}>
          <Stack spacing={3}>
            {/* Basics */}
            <Box>
              <Typography variant="h6" fontWeight={700}>
                Basics
              </Typography>
              <Stack spacing={2} sx={{ mt: 2 }}>
                <TextField
                  label="Name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  size="small"
                  fullWidth
                  required
                  placeholder="friday-smoke"
                />
                <TextField
                  select
                  label="Message Mix"
                  value={planId}
                  onChange={(event) => setPlanId(event.target.value)}
                  size="small"
                  fullWidth
                  required
                  disabled={plans.length === 0}
                >
                  {plans.map((plan) => (
                    <MenuItem key={plan.id} value={plan.id}>
                      {plan.name}
                    </MenuItem>
                  ))}
                  {plans.length === 0 && (
                    <MenuItem value="" disabled>
                      No message mixes
                    </MenuItem>
                  )}
                </TextField>
                <TextField
                  select
                  label="Protocol filter"
                  value={protocol}
                  onChange={(event) => setProtocol(event.target.value)}
                  size="small"
                  fullWidth
                  helperText="Runs every protocol in the message mix unless filtered."
                >
                  <MenuItem value="mixed">Mixed (all)</MenuItem>
                  <MenuItem value="fix">{protocolLabel("fix")} only</MenuItem>
                  <MenuItem value="bin">{protocolLabel("bin")} only</MenuItem>
                </TextField>

                {missingFilterMessage && (
                  <Alert severity="warning">{missingFilterMessage}</Alert>
                )}
              </Stack>
            </Box>

            <Divider />

            {/* Volume & Rate */}
            <Box>
              <Typography variant="h6" fontWeight={700}>
                Volume &amp; Rate
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                Total message volume and per-protocol worker/rate settings.
              </Typography>
              <Stack spacing={2}>
                <Box>
                  <TextField
                    label="Target message volume"
                    value={target}
                    onChange={(event) => setTarget(event.target.value)}
                    size="small"
                    fullWidth
                    placeholder="300M, 1.5m, 250k"
                    helperText={
                      targetNum > 0
                        ? `= ${formatNum(targetNum)} messages · ${formatCountShort(targetNum)}`
                        : "Use k / m / b suffixes"
                    }
                    required
                  />
                  <Stack
                    direction="row"
                    spacing={1}
                    alignItems="center"
                    flexWrap="wrap"
                    useFlexGap
                    sx={{ mt: 1 }}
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
                </Box>

                <Paper
                  variant="outlined"
                  sx={{
                    p: 2,
                    borderRadius: 2,
                    borderLeft: "3px solid #2563eb",
                    opacity: fixActive ? 1 : 0.6,
                  }}
                >
                  <Stack
                    direction={{ xs: "column", sm: "row" }}
                    spacing={2}
                    alignItems={{ sm: "center" }}
                  >
                    <Chip
                      size="small"
                      label={protocolLabel("fix")}
                      color="primary"
                      variant={fixActive ? "filled" : "outlined"}
                      sx={{ minWidth: 86 }}
                    />
                    <TextField
                      label="Target FIX workers"
                      type="number"
                      value={fixWorkers}
                      onChange={(event) => setFixWorkers(event.target.value)}
                      size="small"
                      disabled={!fixActive}
                      inputProps={{ min: 1, step: 1 }}
                      helperText="concurrent workers"
                      sx={{ flex: 1 }}
                    />
                    <TextField
                      label="Rate per FIX worker"
                      type="number"
                      value={fixRate}
                      onChange={(event) => setFixRate(event.target.value)}
                      size="small"
                      disabled={!fixActive}
                      inputProps={{ min: 1, step: 1 }}
                      helperText="msg/s per worker"
                      sx={{ flex: 1 }}
                    />
                  </Stack>
                </Paper>

                <Paper
                  variant="outlined"
                  sx={{
                    p: 2,
                    borderRadius: 2,
                    borderLeft: "3px solid #7c3aed",
                    opacity: binActive ? 1 : 0.6,
                  }}
                >
                  <Stack
                    direction={{ xs: "column", sm: "row" }}
                    spacing={2}
                    alignItems={{ sm: "center" }}
                  >
                    <Chip
                      size="small"
                      label={protocolLabel("bin")}
                      color="secondary"
                      variant={binActive ? "filled" : "outlined"}
                      sx={{ minWidth: 86 }}
                    />
                    <TextField
                      label="Target BIN workers"
                      type="number"
                      value={binWorkers}
                      onChange={(event) => setBinWorkers(event.target.value)}
                      size="small"
                      disabled={!binActive}
                      inputProps={{ min: 1, step: 1 }}
                      helperText="concurrent workers"
                      sx={{ flex: 1 }}
                    />
                    <TextField
                      label="Rate per BIN worker"
                      type="number"
                      value={binRate}
                      onChange={(event) => setBinRate(event.target.value)}
                      size="small"
                      disabled={!binActive}
                      inputProps={{ min: 1, step: 1 }}
                      helperText="msg/s per worker"
                      sx={{ flex: 1 }}
                    />
                  </Stack>
                </Paper>

                <Typography variant="body2" color="text.secondary">
                  Total target rate: <strong>{formatNum(totalRate)}/s</strong> · Estimated
                  duration: <strong>{duration > 0 ? formatDuration(duration) : "—"}</strong>
                </Typography>
              </Stack>
            </Box>

            <Divider />

            {/* Estimation */}
            <Box>
              <Typography variant="h6" fontWeight={700}>
                Estimation
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                Message volume and estimated CPU, storage and bandwidth for this execution.
              </Typography>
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
                      Traffic Volume Estimation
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
                            : "Select a message mix and valid per-protocol load to estimate traffic."}
                        </Typography>
                      )
                    )}
                  </Box>
                </Paper>

              <Typography variant="subtitle1" fontWeight={700} sx={{ mt: 3, mb: 1 }}>
                Resource requirements
              </Typography>
              {!resources.ready && (
                <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                  Enter a message mix, target and per-protocol load to estimate resources.
                </Typography>
              )}
              <Box
                sx={{
                  display: "grid",
                  gap: 2,
                  gridTemplateColumns: { xs: "1fr", md: "repeat(3, 1fr)" },
                }}
              >
                <ResourceCard
                  icon={<MemoryOutlinedIcon fontSize="small" />}
                  label="CPU"
                  value={resources.ready ? `${resources.cpu.toFixed(2)} vCPU` : "—"}
                  breakdown={
                    resources.ready
                      ? `${resources.workers} workers × 0.75 (0.5 driver + 0.25 capture)`
                      : "—"
                  }
                  caption="Parser excluded."
                />
                <ResourceCard
                  icon={<StorageOutlinedIcon fontSize="small" />}
                  label="Storage"
                  value={resources.ready ? formatBytes(resources.totalStorageBytes) : "—"}
                  breakdown={
                    resources.ready
                      ? `capture ${formatBytes(resources.captureBytes)} · parsed ${formatBytes(resources.parsedBytes)}`
                      : "—"
                  }
                  caption="Raw pcap is wave-parsed/deleted — total data volume, not the live PVC footprint."
                />
                <ResourceCard
                  icon={<NetworkCheckOutlinedIcon fontSize="small" />}
                  label="Bandwidth"
                  value={resources.ready ? formatBitrate(resources.totalBits) : "—"}
                  breakdown={
                    resources.ready
                      ? `${protocolLabel("fix")} ${formatBitrate(resources.fixBits)} · ${protocolLabel("bin")} ${formatBitrate(resources.binBits)}`
                      : "—"
                  }
                  caption="Capture traffic is local, not included."
                />
              </Box>
              <Typography
                variant="caption"
                color="text.secondary"
                sx={{ display: "block", mt: 1.5 }}
              >
                0.75 vCPU/worker (0.5 driver + 0.25 capture) · ~60 B/parsed message ·
                +54 B/frame for bandwidth · excludes the parser and wave-parse live PVC.
              </Typography>
            </Box>

            <Divider />

            {/* Endpoints */}
            <Box>
              <Stack
                direction={{ xs: "column", sm: "row" }}
                alignItems={{ sm: "center" }}
                spacing={1.5}
              >
                <Box sx={{ flexGrow: 1 }}>
                  <Typography variant="h6" fontWeight={700}>
                    Endpoints
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    Select the FIX and Binary users (credentials + endpoint) for this
                    execution.
                  </Typography>
                </Box>
                <Button
                  variant="outlined"
                  onClick={randomSelect}
                  disabled={!canRandomSelect}
                  sx={{ whiteSpace: "nowrap" }}
                >
                  Randomly select
                </Button>
              </Stack>

              <Stack
                direction={{ xs: "column", md: "row" }}
                spacing={2}
                sx={{ mt: 2 }}
              >
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <UserPane
                    label={protocolLabel("fix")}
                    color="#2563eb"
                    active={fixActive}
                    required={requiredFix}
                    selectedIds={fixUserIds}
                    users={fixUsers}
                    warning={fixWarning}
                    onToggle={(id) => toggleUser("fix", id)}
                  />
                </Box>
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <UserPane
                    label={protocolLabel("bin")}
                    color="#7c3aed"
                    active={binActive}
                    required={requiredBin}
                    selectedIds={binUserIds}
                    users={binUsers}
                    warning={binWarning}
                    onToggle={(id) => toggleUser("bin", id)}
                  />
                </Box>
              </Stack>

              <Paper variant="outlined" sx={{ mt: 2, borderRadius: 2, overflow: "hidden" }}>
                <Box
                  sx={{
                    px: 2,
                    py: 1.5,
                    bgcolor: "grey.50",
                    borderBottom: "1px solid",
                    borderColor: "divider",
                  }}
                >
                  <Typography variant="subtitle2" fontWeight={700}>
                    Per-endpoint traffic ({endpointTraffic.length}{" "}
                    {endpointTraffic.length === 1 ? "endpoint" : "endpoints"})
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    Aggregated from the selected users.
                  </Typography>
                </Box>
                {endpointTraffic.length === 0 ? (
                  <Box sx={{ p: 2 }}>
                    <Typography variant="body2" color="text.secondary">
                      Select users to calculate per-endpoint traffic.
                    </Typography>
                  </Box>
                ) : (
                  endpointTraffic.map((group, index) => {
                    const rateParts: string[] = [];
                    if (group.fixUsers > 0) {
                      rateParts.push(
                        `${protocolLabel("fix")} ${group.fixUsers} × ${formatNum(fixRateValue)}/s = ${formatNum(group.fixRate)}/s`,
                      );
                    }
                    if (group.binUsers > 0) {
                      rateParts.push(
                        `${protocolLabel("bin")} ${group.binUsers} × ${formatNum(binRateValue)}/s = ${formatNum(group.binRate)}/s`,
                      );
                    }
                    return (
                      <Fragment key={group.endpoint}>
                        <Box sx={{ px: 2, py: 1.5 }}>
                          <Stack
                            direction={{ xs: "column", md: "row" }}
                            spacing={2}
                            alignItems={{ md: "center" }}
                          >
                            <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                              <Stack
                                direction="row"
                                alignItems="center"
                                spacing={1}
                                flexWrap="wrap"
                                useFlexGap
                              >
                                <Typography
                                  variant="body2"
                                  fontWeight={700}
                                  sx={{
                                    fontFamily: "monospace",
                                    wordBreak: "break-all",
                                  }}
                                >
                                  {group.endpoint}
                                </Typography>
                                <Chip
                                  size="small"
                                  variant="outlined"
                                  label={`${group.users.length} ${
                                    group.users.length === 1 ? "user" : "users"
                                  }`}
                                />
                              </Stack>
                              <Stack
                                direction="row"
                                spacing={0.75}
                                flexWrap="wrap"
                                useFlexGap
                                sx={{ mt: 0.75 }}
                              >
                                {group.users.map((user) => (
                                  <Chip
                                    key={user.id}
                                    size="small"
                                    label={`${user.name} · ${protocolLabel(user.protocol)}`}
                                  />
                                ))}
                              </Stack>
                            </Box>
                            <Box
                              sx={{
                                display: "grid",
                                gap: 1.5,
                                gridTemplateColumns: {
                                  xs: "1fr",
                                  sm: "repeat(3, minmax(120px, auto))",
                                },
                                minWidth: { md: 360 },
                              }}
                            >
                              <Box>
                                <Typography
                                  variant="caption"
                                  color="text.secondary"
                                  sx={{ display: "block" }}
                                >
                                  Target rate
                                </Typography>
                                <Typography variant="body2" fontWeight={700}>
                                  {formatNum(group.totalRate)}/s
                                </Typography>
                                <Typography
                                  variant="caption"
                                  color="text.secondary"
                                  sx={{ display: "block" }}
                                >
                                  {rateParts.join(" · ")}
                                </Typography>
                              </Box>
                              <Box>
                                <Typography
                                  variant="caption"
                                  color="text.secondary"
                                  sx={{ display: "block" }}
                                >
                                  Bandwidth
                                </Typography>
                                <Typography variant="body2" fontWeight={700}>
                                  {group.totalBits === null
                                    ? "—"
                                    : formatBitrate(group.totalBits)}
                                </Typography>
                              </Box>
                              <Box>
                                <Typography
                                  variant="caption"
                                  color="text.secondary"
                                  sx={{ display: "block" }}
                                >
                                  Scheduled messages
                                </Typography>
                                <Typography variant="body2" fontWeight={700}>
                                  {group.totalMessages === null
                                    ? "—"
                                    : formatNum(group.totalMessages)}
                                </Typography>
                              </Box>
                            </Box>
                          </Stack>
                        </Box>
                        {index < endpointTraffic.length - 1 && <Divider />}
                      </Fragment>
                    );
                  })
                )}
              </Paper>
            </Box>

            <Divider />

            {/* Execution Deterministic */}
            <Box>
              <Typography variant="h6" fontWeight={700}>
                Execution Deterministic
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                Same seed + same workers reproduces the generated messages.
              </Typography>
              <Stack
                direction={{ xs: "column", sm: "row" }}
                spacing={1.5}
                alignItems={{ sm: "center" }}
                flexWrap="wrap"
                useFlexGap
              >
                <TextField
                  label="Seed"
                  type="number"
                  value={seed}
                  onChange={(event) => setSeed(event.target.value)}
                  size="small"
                  inputProps={{ step: 1 }}
                  sx={{ width: 180 }}
                />
                <Button variant="outlined" onClick={() => setSeed(String(randomSeed()))}>
                  New seed
                </Button>
                <TextField
                  select
                  label="Use previous seed"
                  value=""
                  onChange={(event) => {
                    if (event.target.value !== "") setSeed(event.target.value);
                  }}
                  size="small"
                  disabled={previousSeeds.length === 0}
                  InputLabelProps={{ shrink: true }}
                  SelectProps={{
                    displayEmpty: true,
                    renderValue: () => "Use previous seed",
                  }}
                  sx={{ minWidth: 280 }}
                >
                  <MenuItem value="" disabled>
                    Use previous seed
                  </MenuItem>
                  {previousSeeds.map((run) => (
                    <MenuItem key={run.seed} value={String(run.seed)}>
                      {run.name} · seed {run.seed}
                    </MenuItem>
                  ))}
                </TextField>
              </Stack>
            </Box>

            <Divider />

            <Stack direction="row" justifyContent="flex-end" spacing={1}>
              <Button variant="outlined" onClick={onCancel}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant="contained"
                disabled={submitting || !canLaunch}
              >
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