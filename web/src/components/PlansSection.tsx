import { useEffect, useRef, useState, type FormEvent } from "react";
import AccountTreeOutlinedIcon from "@mui/icons-material/AccountTreeOutlined";
import AddIcon from "@mui/icons-material/Add";
import EditOutlinedIcon from "@mui/icons-material/EditOutlined";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import PlayCircleOutlineIcon from "@mui/icons-material/PlayCircleOutline";
import {
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  MenuItem,
  Paper,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { Plan, Run, Template } from "../types";
import { errorMessage, type NotifyFn, useNotifier } from "../notify";
import { formatDateTime, formatDuration, formatNum } from "../format";
import SectionHeader from "./SectionHeader";
import StateChip from "./StateChip";
import PlanPreview from "./PlanPreview";

interface ItemRow {
  key: number;
  template_id: string;
  weight: string;
}

function PlanEditorDialog({
  open,
  plan,
  templates,
  onClose,
  onSaved,
  notify,
}: {
  open: boolean;
  plan: Plan | null;
  templates: Template[];
  onClose: () => void;
  onSaved: (plan: Plan) => Promise<void>;
  notify: NotifyFn;
}) {
  const keyRef = useRef(0);
  const [name, setName] = useState("");
  const [rate, setRate] = useState("500");
  const [rows, setRows] = useState<ItemRow[]>([]);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setName(plan?.name ?? "");
    setRate(String(plan?.rate_per_worker ?? 500));
    const firstTemplate = templates[0]?.id ?? "";
    if (plan && plan.items.length > 0) {
      setRows(
        plan.items.map((item) => ({
          key: ++keyRef.current,
          template_id: item.template_id,
          weight: String(item.weight),
        })),
      );
    } else {
      setRows([{ key: ++keyRef.current, template_id: firstTemplate, weight: "1" }]);
    }
  }, [open, plan, templates]);

  const addRow = () => {
    setRows((current) => [
      ...current,
      { key: ++keyRef.current, template_id: templates[0]?.id ?? "", weight: "1" },
    ]);
  };

  const updateRow = (key: number, patch: Partial<ItemRow>) => {
    setRows((current) =>
      current.map((row) => (row.key === key ? { ...row, ...patch } : row)),
    );
  };

  const removeRow = (key: number) => {
    setRows((current) => {
      const next = current.filter((row) => row.key !== key);
      return next.length > 0
        ? next
        : [{ key: ++keyRef.current, template_id: templates[0]?.id ?? "", weight: "1" }];
    });
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const items = rows
      .filter((row) => row.template_id)
      .map((row) => ({ template_id: row.template_id, weight: Number(row.weight) || 0 }));
    if (!name.trim()) {
      notify("Name is required", "error");
      return;
    }
    if (items.length === 0) {
      notify("Add at least one template", "error");
      return;
    }
    const rateNum = Number(rate);
    setSubmitting(true);
    try {
      const payload = {
        name: name.trim(),
        rate_per_worker: Number.isFinite(rateNum) && rateNum > 0 ? rateNum : 500,
        items,
      };
      const saved = plan ? await api.updatePlan(plan.id, payload) : await api.createPlan(payload);
      notify(plan ? "Plan saved" : "Plan created");
      await onSaved(saved);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <Box component="form" onSubmit={submit}>
        <DialogTitle>{plan ? "Edit plan" : "New plan"}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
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
              />
              <TextField
                label="Rate per worker"
                type="number"
                value={rate}
                onChange={(event) => setRate(event.target.value)}
                size="small"
                inputProps={{ min: 1, step: 1 }}
                helperText="messages / second / worker"
              />
            </Box>

            <Typography variant="subtitle2" fontWeight={700}>
              Template mix
            </Typography>
            <Stack spacing={1}>
              {rows.map((row) => (
                <Box
                  key={row.key}
                  sx={{
                    display: "grid",
                    gap: 1,
                    alignItems: "center",
                    gridTemplateColumns: { xs: "1fr", sm: "2fr 1fr auto" },
                  }}
                >
                  <TextField
                    select
                    label="Template"
                    value={row.template_id}
                    onChange={(event) =>
                      updateRow(row.key, { template_id: event.target.value })
                    }
                    size="small"
                  >
                    {templates.map((template) => (
                      <MenuItem key={template.id} value={template.id}>
                        {template.name}
                      </MenuItem>
                    ))}
                  </TextField>
                  <TextField
                    label="Weight"
                    type="number"
                    value={row.weight}
                    onChange={(event) => updateRow(row.key, { weight: event.target.value })}
                    size="small"
                    inputProps={{ min: 0, step: "any" }}
                  />
                  <Button color="error" onClick={() => removeRow(row.key)}>
                    Remove
                  </Button>
                </Box>
              ))}
            </Stack>
            <Box>
              <Button onClick={addRow}>Add template row</Button>
            </Box>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={submitting}>
            {submitting ? "Saving..." : "Save"}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}

function PlanRuns({
  planId,
  onOpenRun,
  notify,
}: {
  planId: string;
  onOpenRun: (id: string) => void;
  notify: NotifyFn;
}) {
  const [runs, setRuns] = useState<Run[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setLoading(true);
      try {
        const list = await api.listPlanRuns(planId);
        if (!cancelled) setRuns(list);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planId]);

  return (
    <Box>
      <Stack direction="row" alignItems="center" spacing={1} sx={{ mb: 1 }}>
        <Typography variant="subtitle1" fontWeight={700}>
          Runs
        </Typography>
        {loading && <CircularProgress size={16} />}
      </Stack>
      <TableContainer>
        <Table size="small">
        <TableHead>
          <TableRow>
            <TableCell>Name</TableCell>
            <TableCell>State</TableCell>
            <TableCell align="right">Messages</TableCell>
            <TableCell align="right">Duration</TableCell>
            <TableCell>Started</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {runs.map((run) => (
            <TableRow
              key={run.id}
              hover
              onClick={() => onOpenRun(run.id)}
              tabIndex={0}
              onKeyDown={(event) => {
                if (event.target !== event.currentTarget) return;
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onOpenRun(run.id);
                }
              }}
              sx={{ cursor: "pointer" }}
            >
              <TableCell sx={{ fontWeight: 600, whiteSpace: "nowrap" }}>
                {run.name}
              </TableCell>
              <TableCell>
                <StateChip state={run.state} />
              </TableCell>
              <TableCell align="right">{formatNum(run.target_messages)}</TableCell>
              <TableCell align="right">{formatDuration(run.duration_sec)}</TableCell>
              <TableCell sx={{ whiteSpace: "nowrap" }}>
                {formatDateTime(run.started_at)}
              </TableCell>
            </TableRow>
          ))}
          {!loading && runs.length === 0 && (
            <TableRow>
              <TableCell colSpan={5}>
                <Typography color="text.secondary">
                  No runs for this plan yet.
                </Typography>
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      </TableContainer>
    </Box>
  );
}

export default function PlansSection({
  selectedPlanId,
  onSelectPlan,
  onOpenRun,
  onLaunch,
}: {
  selectedPlanId: string;
  onSelectPlan: (id: string) => void;
  onOpenRun: (id: string) => void;
  onLaunch: (planId: string) => void;
}) {
  const [plans, setPlans] = useState<Plan[]>([]);
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Plan | null>(null);
  const { notify, node } = useNotifier();

  const load = async () => {
    setLoading(true);
    try {
      const [planList, templateList] = await Promise.all([
        api.listPlans(),
        api.listTemplates(),
      ]);
      setPlans(planList);
      setTemplates(templateList);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const selected = plans.find((plan) => plan.id === selectedPlanId) ?? plans[0];
  const templateName = (id: string) =>
    templates.find((template) => template.id === id)?.name ?? id;

  const remove = async (plan: Plan) => {
    if (!window.confirm(`Delete plan "${plan.name}"?`)) return;
    try {
      await api.deletePlan(plan.id);
      notify("Plan deleted");
      onSelectPlan("");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <Box>
      <SectionHeader
        icon={<AccountTreeOutlinedIcon />}
        title="Plans"
        subtitle="Weighted template mixes with a per-worker send rate."
        action={
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={() => {
              setEditing(null);
              setEditorOpen(true);
            }}
            disabled={templates.length === 0}
          >
            New plan
          </Button>
        }
      />

      <Stack spacing={3}>
        <Paper elevation={2} sx={{ borderRadius: 2, overflow: "hidden" }}>
          <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 1 }}>
            <Typography variant="subtitle1" fontWeight={700} sx={{ flexGrow: 1 }}>
              All plans
            </Typography>
            {loading && <CircularProgress size={18} />}
          </Box>
          <TableContainer sx={{ maxHeight: 320 }}>
          <Table size="small" stickyHeader>
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell align="right">Rate/worker</TableCell>
                <TableCell align="right">Templates</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {plans.map((plan) => (
                <TableRow
                  key={plan.id}
                  hover
                  selected={selected?.id === plan.id}
                  onClick={() => onSelectPlan(plan.id)}
                  tabIndex={0}
                  onKeyDown={(event) => {
                    if (event.target !== event.currentTarget) return;
                    if (event.key === "Enter" || event.key === " ") {
                      event.preventDefault();
                      onSelectPlan(plan.id);
                    }
                  }}
                  sx={{ cursor: "pointer" }}
                >
                  <TableCell sx={{ fontWeight: 600 }}>{plan.name}</TableCell>
                  <TableCell align="right">{plan.rate_per_worker}</TableCell>
                  <TableCell align="right">{plan.items?.length ?? 0}</TableCell>
                </TableRow>
              ))}
              {!loading && plans.length === 0 && (
                <TableRow>
                  <TableCell colSpan={3}>
                    <Typography color="text.secondary">No plans yet.</Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
          </TableContainer>
        </Paper>

        {selected ? (
          <Paper elevation={2} sx={{ p: 3, borderRadius: 2 }}>
            <Stack
              direction="row"
              alignItems="center"
              spacing={1}
              flexWrap="wrap"
              useFlexGap
              sx={{ mb: 2 }}
            >
              <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                <Typography variant="h6" noWrap>
                  {selected.name}
                </Typography>
                <Typography variant="body2" color="text.secondary">
                  {selected.rate_per_worker} msg/s per worker · {selected.items.length} template
                  {selected.items.length === 1 ? "" : "s"}
                </Typography>
              </Box>
              <Button
                variant="contained"
                startIcon={<PlayCircleOutlineIcon />}
                onClick={() => onLaunch(selected.id)}
                sx={{ whiteSpace: "nowrap" }}
              >
                Launch run
              </Button>
              <Button
                variant="outlined"
                startIcon={<EditOutlinedIcon />}
                onClick={() => {
                  setEditing(selected);
                  setEditorOpen(true);
                }}
                sx={{ whiteSpace: "nowrap" }}
              >
                Edit
              </Button>
              <Button
                color="error"
                startIcon={<DeleteOutlineIcon />}
                onClick={() => void remove(selected)}
                sx={{ whiteSpace: "nowrap" }}
              >
                Delete
              </Button>
            </Stack>

            <Typography variant="subtitle2" fontWeight={700} sx={{ mb: 1 }}>
              Template mix
            </Typography>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap sx={{ mb: 2 }}>
              {selected.items.map((item, index) => (
                <Chip
                  key={`${item.template_id}-${index}`}
                  label={`${templateName(item.template_id)} × ${item.weight}`}
                  variant="outlined"
                />
              ))}
            </Stack>

            <Divider sx={{ my: 2 }} />
            <PlanPreview planId={selected.id} notify={notify} />

            <Divider sx={{ my: 2 }} />
            <PlanRuns planId={selected.id} onOpenRun={onOpenRun} notify={notify} />
          </Paper>
        ) : (
          <Paper variant="outlined" sx={{ p: 4, borderRadius: 2 }}>
            <Typography color="text.secondary">
              {templates.length === 0
                ? "Create a template first, then build a plan."
                : "Create a plan to get started."}
            </Typography>
          </Paper>
        )}
      </Stack>

      <PlanEditorDialog
        open={editorOpen}
        plan={editing}
        templates={templates}
        notify={notify}
        onClose={() => setEditorOpen(false)}
        onSaved={async (saved) => {
          setEditorOpen(false);
          await load();
          onSelectPlan(saved.id);
        }}
      />

      {node}
    </Box>
  );
}