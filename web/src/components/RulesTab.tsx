import { useEffect, useState, type FormEvent } from "react";
import {
  Alert,
  Box,
  Button,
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
import type { Rule, Template } from "../types";
import { errorMessage, useNotifier } from "../notify";

const RULE_TYPES = [
  "seq",
  "int_range",
  "decimal_range",
  "normal",
  "choice",
  "weighted",
  "lookup",
  "timestamp",
] as const;

const RULE_EXAMPLES: Record<string, string> = {
  seq: '{"prefix":"ORD","start":1,"step":1}',
  int_range: '{"min":1,"max":1000}',
  decimal_range: '{"min":0,"max":100,"decimals":2}',
  normal: '{"mean":0,"std":1}',
  choice: '{"values":["A","B","C"]}',
  weighted: '{"values":{"A":3,"B":1}}',
  lookup: '{"instrument":"AAPL","field":"tickSize"}',
  timestamp: '{"format":"2006-01-02T15:04:05Z07:00"}',
};

export default function RulesTab() {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [templateId, setTemplateId] = useState("");
  const [rules, setRules] = useState<Rule[]>([]);
  const [loadingTemplates, setLoadingTemplates] = useState(true);
  const [loadingRules, setLoadingRules] = useState(false);
  const [field, setField] = useState("");
  const [type, setType] = useState<string>("seq");
  const [params, setParams] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const { notify, node } = useNotifier();

  useEffect(() => {
    let cancelled = false;
    (async () => {
      setLoadingTemplates(true);
      try {
        const list = await api.listTemplates();
        if (cancelled) return;
        setTemplates(list);
        setTemplateId((current) => current || list[0]?.id || "");
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      } finally {
        if (!cancelled) setLoadingTemplates(false);
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!templateId) {
      setRules([]);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoadingRules(true);
      try {
        const list = await api.listRules(templateId);
        if (!cancelled) setRules(list);
      } catch (err) {
        if (!cancelled) notify(errorMessage(err), "error");
      } finally {
        if (!cancelled) setLoadingRules(false);
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [templateId]);

  const add = async (event: FormEvent) => {
    event.preventDefault();
    if (!templateId) {
      notify("Select a template first", "error");
      return;
    }
    let parsed: Record<string, unknown> = {};
    const raw = params.trim();
    if (raw) {
      try {
        parsed = JSON.parse(raw) as Record<string, unknown>;
      } catch {
        notify("Params must be valid JSON", "error");
        return;
      }
    }
    setSubmitting(true);
    try {
      await api.createRule({
        template_id: templateId,
        field: field.trim(),
        type,
        params: parsed,
      });
      setField("");
      notify("Rule added");
      setRules(await api.listRules(templateId));
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  const remove = async (rule: Rule) => {
    try {
      await api.deleteRule(rule.id);
      notify("Rule deleted");
      setRules(await api.listRules(templateId));
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <Stack spacing={3}>
      <Paper variant="outlined" sx={{ p: 2 }}>
        <Stack direction={{ xs: "column", sm: "row" }} spacing={2} alignItems={{ sm: "center" }}>
          <TextField
            select
            label="Template"
            value={templateId}
            onChange={(event) => setTemplateId(event.target.value)}
            sx={{ minWidth: 280 }}
            size="small"
            disabled={loadingTemplates || templates.length === 0}
          >
            {templates.map((template) => (
              <MenuItem key={template.id} value={template.id}>
                {template.name} ({template.protocol})
              </MenuItem>
            ))}
          </TextField>
          {(loadingTemplates || loadingRules) && <CircularProgress size={22} />}
        </Stack>
        {!loadingTemplates && templates.length === 0 && (
          <Alert severity="info" sx={{ mt: 2 }}>
            Create a template first, then add rules to it.
          </Alert>
        )}
      </Paper>

      <Paper variant="outlined">
        <Box sx={{ p: 2 }}>
          <Typography variant="h6">Rules</Typography>
        </Box>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Field</TableCell>
              <TableCell>Type</TableCell>
              <TableCell>Params</TableCell>
              <TableCell align="right">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {rules.map((rule) => (
              <TableRow key={rule.id} hover>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{rule.field}</TableCell>
                <TableCell>{rule.type}</TableCell>
                <TableCell>
                  <Box component="code" sx={{ fontSize: 12, wordBreak: "break-all" }}>
                    {JSON.stringify(rule.params ?? {})}
                  </Box>
                </TableCell>
                <TableCell align="right">
                  <Button size="small" color="error" onClick={() => void remove(rule)}>
                    Delete
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {!loadingRules && templateId && rules.length === 0 && (
              <TableRow>
                <TableCell colSpan={4}>
                  <Typography color="text.secondary">No rules for this template.</Typography>
                </TableCell>
              </TableRow>
            )}
            {!templateId && (
              <TableRow>
                <TableCell colSpan={4}>
                  <Typography color="text.secondary">
                    Select a template to view its rules.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="h6" gutterBottom>
          Add rule
        </Typography>
        <Box component="form" onSubmit={add}>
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
                required
                size="small"
                placeholder="ClOrdID"
              />
              <TextField
                select
                label="Type"
                value={type}
                onChange={(event) => setType(event.target.value)}
                size="small"
              >
                {RULE_TYPES.map((value) => (
                  <MenuItem key={value} value={value}>
                    {value}
                  </MenuItem>
                ))}
              </TextField>
            </Box>
            <TextField
              label="Params (JSON)"
              value={params}
              onChange={(event) => setParams(event.target.value)}
              fullWidth
              multiline
              minRows={3}
              size="small"
              placeholder={RULE_EXAMPLES[type]}
              InputProps={{ sx: { fontFamily: "monospace" } }}
              helperText={`Example for ${type}: ${RULE_EXAMPLES[type]}`}
            />
            <Box>
              <Button
                type="submit"
                variant="contained"
                disabled={submitting || !templateId}
              >
                {submitting ? "Adding..." : "Add rule"}
              </Button>
            </Box>
          </Stack>
        </Box>
      </Paper>

      {node}
    </Stack>
  );
}