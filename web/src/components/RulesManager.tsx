import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  Box,
  Button,
  CircularProgress,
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
import type { Rule, Template } from "../types";
import { errorMessage, type NotifyFn } from "../notify";
import {
  ADVANCED_EXAMPLES,
  ADVANCED_TYPES,
  mechanismLabel,
  ruleSummary,
} from "../rules";

type Mechanism = "seq" | "range" | "list" | "ref" | "advanced";
type Direction = "increase" | "decrease";
type RangeType = "int_range" | "decimal_range";
type ListType = "choice" | "weighted";

interface RuleDraft {
  type: string;
  params: Record<string, unknown>;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function paramString(value: unknown, fallback: string): string {
  if (value === undefined || value === null) return fallback;
  return String(value);
}

function buildRule(
  mechanism: Mechanism,
  field: string,
  direction: Direction,
  prefix: string,
  start: string,
  step: string,
  rangeType: RangeType,
  min: string,
  max: string,
  decimals: string,
  listType: ListType,
  valuesText: string,
  advancedType: string,
  advancedParams: string,
  refField: string,
  refTemplate: string,
  refMode: string,
  refLookback: string,
): RuleDraft | { error: string } {
  if (!field.trim()) return { error: "Field is required" };

  if (mechanism === "seq") {
    const startNum = Number(start);
    const stepNum = Number(step);
    if (!Number.isFinite(startNum) || !Number.isFinite(stepNum)) {
      return { error: "Start and step must be numbers" };
    }
    const magnitude = Math.abs(stepNum);
    return {
      type: "seq",
      params: {
        prefix,
        start: startNum,
        step: direction === "decrease" ? -magnitude : magnitude,
      },
    };
  }

  if (mechanism === "range") {
    const lo = Number(min);
    const hi = Number(max);
    if (!Number.isFinite(lo) || !Number.isFinite(hi)) {
      return { error: "Min and max must be numbers" };
    }
    if (rangeType === "int_range") {
      return {
        type: "int_range",
        params: { min: Math.round(lo), max: Math.round(hi) },
      };
    }
    const places = Number(decimals);
    return {
      type: "decimal_range",
      params: {
        min: lo,
        max: hi,
        decimals: Number.isFinite(places) ? Math.max(0, Math.round(places)) : 2,
      },
    };
  }

  if (mechanism === "list") {
    const parts = valuesText
      .split(/[\n,]+/)
      .map((part) => part.trim())
      .filter((part) => part !== "");
    if (listType === "choice") {
      if (parts.length === 0) return { error: "Add at least one value" };
      return { type: "choice", params: { values: parts } };
    }
    const values: Record<string, number> = {};
    for (const part of parts) {
      const index = part.lastIndexOf(":");
      if (index <= 0) {
        return { error: "Weighted values must use value:weight" };
      }
      const name = part.slice(0, index).trim();
      const weight = Number(part.slice(index + 1).trim());
      if (!name || !Number.isFinite(weight)) {
        return { error: "Weighted values must use value:weight" };
      }
      values[name] = weight;
    }
    if (Object.keys(values).length === 0) {
      return { error: "Add at least one weighted value" };
    }
    return { type: "weighted", params: { values } };
  }

  if (mechanism === "ref") {
    const lookback = Number(refLookback);
    if (!Number.isFinite(lookback) || lookback <= 0) {
      return { error: "Lookback must be a positive number" };
    }
    const params: Record<string, unknown> = {
      ref_field: refField.trim() || "ClOrdID",
      mode: refMode === "random" ? "random" : "previous",
      max_lookback: Math.round(lookback),
    };
    if (refTemplate) params.template_id = refTemplate;
    return { type: "ref", params };
  }

  let parsed: Record<string, unknown> = {};
  const raw = advancedParams.trim();
  if (raw) {
    try {
      parsed = JSON.parse(raw) as Record<string, unknown>;
    } catch {
      return { error: "Advanced params must be valid JSON" };
    }
  }
  return { type: advancedType, params: parsed };
}

export default function RulesManager({
  templateId,
  templates,
  notify,
}: {
  templateId: string;
  templates: Template[];
  notify: NotifyFn;
}) {
  const [rules, setRules] = useState<Rule[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const formRef = useRef<HTMLDivElement>(null);

  const [field, setField] = useState("");
  const [mechanism, setMechanism] = useState<Mechanism>("seq");
  const [direction, setDirection] = useState<Direction>("increase");
  const [prefix, setPrefix] = useState("ID");
  const [start, setStart] = useState("1");
  const [step, setStep] = useState("1");
  const [rangeType, setRangeType] = useState<RangeType>("int_range");
  const [min, setMin] = useState("1");
  const [max, setMax] = useState("100");
  const [decimals, setDecimals] = useState("2");
  const [listType, setListType] = useState<ListType>("choice");
  const [valuesText, setValuesText] = useState("A, B, C");
  const [advancedType, setAdvancedType] = useState<string>("normal");
  const [advancedParams, setAdvancedParams] = useState(ADVANCED_EXAMPLES.normal);

  const [refField, setRefField] = useState("ClOrdID");
  const [refTemplate, setRefTemplate] = useState("");
  const [refMode, setRefMode] = useState<"previous" | "random">("previous");
  const [refLookback, setRefLookback] = useState("1000");

  const load = async () => {
    setLoading(true);
    try {
      setRules(await api.listRules(templateId));
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLoading(false);
    }
  };

  function resetForm() {
    setEditingId(null);
    setField("");
    setMechanism("seq");
    setDirection("increase");
    setPrefix("ID");
    setStart("1");
    setStep("1");
    setRangeType("int_range");
    setMin("1");
    setMax("100");
    setDecimals("2");
    setListType("choice");
    setValuesText("A, B, C");
    setAdvancedType("normal");
    setAdvancedParams(ADVANCED_EXAMPLES.normal);
    setRefField("ClOrdID");
    setRefTemplate("");
    setRefMode("previous");
    setRefLookback("1000");
  }

  useEffect(() => {
    resetForm();
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [templateId]);

  const startEdit = (rule: Rule) => {
    const params = isRecord(rule.params) ? rule.params : {};
    setEditingId(rule.id);
    setField(rule.field);

    switch (rule.type) {
      case "seq": {
        setMechanism("seq");
        setPrefix(paramString(params.prefix, ""));
        setStart(paramString(params.start, "1"));
        const stepValue = Number(params.step);
        setDirection(Number.isFinite(stepValue) && stepValue < 0 ? "decrease" : "increase");
        setStep(Number.isFinite(stepValue) ? String(Math.abs(stepValue)) : "1");
        break;
      }
      case "int_range":
      case "decimal_range": {
        setMechanism("range");
        setRangeType(rule.type);
        setMin(paramString(params.min, "1"));
        setMax(paramString(params.max, "100"));
        setDecimals(paramString(params.decimals, "2"));
        break;
      }
      case "choice":
      case "weighted": {
        setMechanism("list");
        setListType(rule.type);
        if (rule.type === "choice") {
          const values = Array.isArray(params.values) ? params.values : [];
          setValuesText(values.map((value) => String(value)).join(", "));
        } else {
          const values = isRecord(params.values) ? params.values : {};
          setValuesText(
            Object.entries(values)
              .map(([name, weight]) => `${name}:${String(weight)}`)
              .join(", "),
          );
        }
        break;
      }
      case "ref": {
        setMechanism("ref");
        setRefField(paramString(params.ref_field, "ClOrdID"));
        setRefTemplate(paramString(params.template_id, ""));
        setRefMode(params.mode === "random" ? "random" : "previous");
        setRefLookback(paramString(params.max_lookback, "1000"));
        break;
      }
      default: {
        setMechanism("advanced");
        setAdvancedType(rule.type);
        setAdvancedParams(JSON.stringify(params, null, 2));
        break;
      }
    }

    formRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    const built = buildRule(
      mechanism,
      field,
      direction,
      prefix,
      start,
      step,
      rangeType,
      min,
      max,
      decimals,
      listType,
      valuesText,
      advancedType,
      advancedParams,
      refField,
      refTemplate,
      refMode,
      refLookback,
    );
    if ("error" in built) {
      notify(built.error, "error");
      return;
    }
    setSaving(true);
    try {
      const input = {
        template_id: templateId,
        field: field.trim(),
        type: built.type,
        params: built.params,
      };
      if (editingId) {
        await api.updateRule(editingId, input);
        notify("Rule updated");
      } else {
        await api.createRule(input);
        notify("Rule added");
      }
      resetForm();
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSaving(false);
    }
  };

  const remove = async (rule: Rule) => {
    try {
      await api.deleteRule(rule.id);
      if (editingId === rule.id) resetForm();
      notify("Rule deleted");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <Box>
      <Stack direction="row" alignItems="center" spacing={1} sx={{ mb: 1 }}>
        <Typography variant="subtitle1" fontWeight={700}>
          Rules
        </Typography>
        {loading && <CircularProgress size={16} />}
      </Stack>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        Each rule fills one message field using a value mechanism.
      </Typography>

      <Paper variant="outlined" sx={{ borderRadius: 2, overflow: "hidden" }}>
        <TableContainer>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Field</TableCell>
              <TableCell>Mechanism</TableCell>
              <TableCell>Params</TableCell>
              <TableCell align="right">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {rules.map((rule) => (
              <TableRow key={rule.id} hover>
                <TableCell sx={{ whiteSpace: "nowrap", fontWeight: 600 }}>
                  {rule.field}
                </TableCell>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{mechanismLabel(rule)}</TableCell>
                <TableCell>
                  <Box component="code" sx={{ fontSize: 12, wordBreak: "break-word" }}>
                    {ruleSummary(rule)}
                  </Box>
                </TableCell>
                <TableCell align="right" sx={{ whiteSpace: "nowrap" }}>
                  <Button size="small" onClick={() => startEdit(rule)}>
                    Edit
                  </Button>
                  <Button size="small" color="error" onClick={() => void remove(rule)}>
                    Delete
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {!loading && rules.length === 0 && (
              <TableRow>
                <TableCell colSpan={4}>
                  <Typography color="text.secondary">
                    No rules yet. Add one below to populate message fields.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
        </TableContainer>
      </Paper>

      <Paper ref={formRef} variant="outlined" sx={{ p: 2, borderRadius: 2, mt: 2 }}>
        <Typography variant="subtitle2" fontWeight={700} gutterBottom>
          {editingId ? "Edit rule" : "Add rule"}
        </Typography>
        <Box component="form" onSubmit={save}>
          <Stack spacing={2}>
            <Box
              sx={{
                display: "grid",
                gap: 2,
                gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr" },
              }}
            >
              <TextField
                label="Field"
                value={field}
                onChange={(event) => setField(event.target.value)}
                size="small"
                placeholder="ClOrdID"
                required
              />
              <TextField
                select
                label="Mechanism"
                value={mechanism}
                onChange={(event) => setMechanism(event.target.value as Mechanism)}
                size="small"
              >
                <MenuItem value="seq">Increase / Decrease</MenuItem>
                <MenuItem value="range">Random from range</MenuItem>
                <MenuItem value="list">Random from list</MenuItem>
                <MenuItem value="ref">Reference previous order</MenuItem>
                <MenuItem value="advanced">Advanced</MenuItem>
              </TextField>
            </Box>

            {mechanism === "seq" && (
              <Box
                sx={{
                  display: "grid",
                  gap: 2,
                  gridTemplateColumns: { xs: "1fr", sm: "repeat(4, 1fr)" },
                }}
              >
                <TextField
                  select
                  label="Direction"
                  value={direction}
                  onChange={(event) => setDirection(event.target.value as Direction)}
                  size="small"
                >
                  <MenuItem value="increase">Increase</MenuItem>
                  <MenuItem value="decrease">Decrease</MenuItem>
                </TextField>
                <TextField
                  label="Prefix"
                  value={prefix}
                  onChange={(event) => setPrefix(event.target.value)}
                  size="small"
                />
                <TextField
                  label="Start"
                  type="number"
                  value={start}
                  onChange={(event) => setStart(event.target.value)}
                  size="small"
                />
                <TextField
                  label="Step"
                  type="number"
                  value={step}
                  onChange={(event) => setStep(event.target.value)}
                  size="small"
                  inputProps={{ min: 0, step: "any" }}
                />
              </Box>
            )}

            {mechanism === "range" && (
              <Box
                sx={{
                  display: "grid",
                  gap: 2,
                  gridTemplateColumns: { xs: "1fr", sm: "repeat(4, 1fr)" },
                }}
              >
                <TextField
                  select
                  label="Kind"
                  value={rangeType}
                  onChange={(event) => setRangeType(event.target.value as RangeType)}
                  size="small"
                >
                  <MenuItem value="int_range">Integer</MenuItem>
                  <MenuItem value="decimal_range">Decimal</MenuItem>
                </TextField>
                <TextField
                  label="Min"
                  type="number"
                  value={min}
                  onChange={(event) => setMin(event.target.value)}
                  size="small"
                />
                <TextField
                  label="Max"
                  type="number"
                  value={max}
                  onChange={(event) => setMax(event.target.value)}
                  size="small"
                />
                {rangeType === "decimal_range" && (
                  <TextField
                    label="Decimals"
                    type="number"
                    value={decimals}
                    onChange={(event) => setDecimals(event.target.value)}
                    size="small"
                    inputProps={{ min: 0, step: 1 }}
                  />
                )}
              </Box>
            )}

            {mechanism === "list" && (
              <Box
                sx={{
                  display: "grid",
                  gap: 2,
                  gridTemplateColumns: { xs: "1fr", sm: "1fr 2fr" },
                }}
              >
                <TextField
                  select
                  label="Kind"
                  value={listType}
                  onChange={(event) => setListType(event.target.value as ListType)}
                  size="small"
                >
                  <MenuItem value="choice">Uniform</MenuItem>
                  <MenuItem value="weighted">Weighted</MenuItem>
                </TextField>
                <TextField
                  label={listType === "choice" ? "Values (comma separated)" : "Values (value:weight)"}
                  value={valuesText}
                  onChange={(event) => setValuesText(event.target.value)}
                  size="small"
                  multiline
                  minRows={2}
                  placeholder={listType === "choice" ? "A, B, C" : "A:3, B:1"}
                />
              </Box>
            )}

            {mechanism === "ref" && (
              <Stack spacing={2}>
                <Box
                  sx={{
                    display: "grid",
                    gap: 2,
                    gridTemplateColumns: { xs: "1fr", sm: "repeat(2, 1fr)" },
                  }}
                >
                  <TextField
                    label="Referenced field"
                    value={refField}
                    onChange={(event) => setRefField(event.target.value)}
                    size="small"
                    fullWidth
                    helperText="e.g. ClOrdID"
                  />
                  <TextField
                    select
                    label="Reference message"
                    value={refTemplate}
                    onChange={(event) => setRefTemplate(event.target.value)}
                    size="small"
                    fullWidth
                    helperText="Which prior message supplies the id"
                  >
                    <MenuItem value="">Any message with the field</MenuItem>
                    {templates.map((template) => (
                      <MenuItem key={template.id} value={template.id}>
                        {template.name}
                      </MenuItem>
                    ))}
                  </TextField>
                </Box>
                <Box
                  sx={{
                    display: "grid",
                    gap: 2,
                    gridTemplateColumns: { xs: "1fr", sm: "repeat(2, 1fr)" },
                  }}
                >
                  <TextField
                    select
                    label="Source"
                    value={refMode}
                    onChange={(event) => setRefMode(event.target.value as "previous" | "random")}
                    size="small"
                    fullWidth
                  >
                    <MenuItem value="previous">Previous order</MenuItem>
                    <MenuItem value="random">Random prior order</MenuItem>
                  </TextField>
                  <TextField
                    label="Max lookback"
                    type="number"
                    value={refLookback}
                    onChange={(event) => setRefLookback(event.target.value)}
                    size="small"
                    fullWidth
                    inputProps={{ min: 1, step: 1 }}
                  />
                </Box>
                <Typography variant="caption" color="text.secondary">
                  Fills a field (for example OrigClOrdID / tag 41) with a previously generated
                  ClOrdID from the same shard. Live generation skips the message when no prior
                  reference is available.
                </Typography>
              </Stack>
            )}

            {mechanism === "advanced" && (
              <Box
                sx={{
                  display: "grid",
                  gap: 2,
                  gridTemplateColumns: { xs: "1fr", sm: "1fr 2fr" },
                }}
              >
                <TextField
                  select
                  label="Kind"
                  value={advancedType}
                  onChange={(event) => {
                    const value = event.target.value;
                    setAdvancedType(value);
                    setAdvancedParams(
                      ADVANCED_EXAMPLES[value as keyof typeof ADVANCED_EXAMPLES] ?? "",
                    );
                  }}
                  size="small"
                >
                  {ADVANCED_TYPES.map((value) => (
                    <MenuItem key={value} value={value}>
                      {value}
                    </MenuItem>
                  ))}
                </TextField>
                <TextField
                  label="Params (JSON)"
                  value={advancedParams}
                  onChange={(event) => setAdvancedParams(event.target.value)}
                  size="small"
                  multiline
                  minRows={2}
                  placeholder={ADVANCED_EXAMPLES[advancedType as keyof typeof ADVANCED_EXAMPLES]}
                  InputProps={{ sx: { fontFamily: "monospace" } }}
                />
              </Box>
            )}

            <Stack direction="row" spacing={1}>
              <Button type="submit" variant="contained" disabled={saving}>
                {saving ? "Saving..." : editingId ? "Save rule" : "Add rule"}
              </Button>
              {editingId && (
                <Button variant="outlined" onClick={resetForm} disabled={saving}>
                  Cancel
                </Button>
              )}
            </Stack>
          </Stack>
        </Box>
      </Paper>
    </Box>
  );
}