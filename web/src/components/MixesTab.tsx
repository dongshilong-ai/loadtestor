import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  Alert,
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
import type { Mix, Template } from "../types";
import { errorMessage, useNotifier } from "../notify";

interface Row {
  key: number;
  template_id: string;
  weight: string;
}

export default function MixesTab() {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [mixes, setMixes] = useState<Mix[]>([]);
  const [loading, setLoading] = useState(true);
  const [name, setName] = useState("");
  const [rows, setRows] = useState<Row[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const keyRef = useRef(0);
  const { notify, node } = useNotifier();

  const makeRow = (templateId = ""): Row => ({
    key: ++keyRef.current,
    template_id: templateId,
    weight: "1",
  });

  const load = async () => {
    setLoading(true);
    try {
      const [templateList, mixList] = await Promise.all([
        api.listTemplates(),
        api.listMixes(),
      ]);
      setTemplates(templateList);
      setMixes(mixList);
      const firstId = templateList[0]?.id ?? "";
      setRows((current) => {
        const next = current.length > 0 ? current : [makeRow(firstId)];
        return next.map((row) =>
          row.template_id ? row : { ...row, template_id: firstId },
        );
      });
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

  const templateName = (id: string) =>
    templates.find((template) => template.id === id)?.name ?? id;

  const updateRow = (key: number, patch: Partial<Row>) => {
    setRows((current) =>
      current.map((row) => (row.key === key ? { ...row, ...patch } : row)),
    );
  };

  const addRow = () => {
    setRows((current) => [...current, makeRow(templates[0]?.id ?? "")]);
  };

  const removeRow = (key: number) => {
    setRows((current) => {
      const next = current.filter((row) => row.key !== key);
      return next.length > 0 ? next : [makeRow(templates[0]?.id ?? "")];
    });
  };

  const create = async (event: FormEvent) => {
    event.preventDefault();
    const items = rows
      .filter((row) => row.template_id)
      .map((row) => ({
        template_id: row.template_id,
        weight: Number(row.weight) || 0,
      }));
    if (items.length === 0) {
      notify("Add at least one template row", "error");
      return;
    }
    setSubmitting(true);
    try {
      await api.createMix({ name: name.trim(), items });
      setName("");
      setRows([makeRow(templates[0]?.id ?? "")]);
      notify("Mix created");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Stack spacing={3}>
      <Paper variant="outlined">
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 2 }}>
          <Typography variant="h6" sx={{ flexGrow: 1 }}>
            Mixes
          </Typography>
          {loading && <CircularProgress size={22} />}
        </Box>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Items</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {mixes.map((mix) => (
              <TableRow key={mix.id} hover>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{mix.name}</TableCell>
                <TableCell>
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                    {(mix.items ?? []).map((item, index) => (
                      <Chip
                        key={`${mix.id}-${item.template_id}-${index}`}
                        size="small"
                        label={`${templateName(item.template_id)} x ${item.weight}`}
                      />
                    ))}
                    {(mix.items ?? []).length === 0 && (
                      <Typography color="text.secondary">No items</Typography>
                    )}
                  </Stack>
                </TableCell>
              </TableRow>
            ))}
            {!loading && mixes.length === 0 && (
              <TableRow>
                <TableCell colSpan={2}>
                  <Typography color="text.secondary">No mixes yet.</Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="h6" gutterBottom>
          New mix
        </Typography>
        {templates.length === 0 && !loading ? (
          <Alert severity="info">Create a template first to build a mix.</Alert>
        ) : (
          <Box component="form" onSubmit={create}>
            <Stack spacing={2}>
              <TextField
                label="Name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                required
                fullWidth
                size="small"
              />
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
                          {template.name} ({template.protocol})
                        </MenuItem>
                      ))}
                    </TextField>
                    <TextField
                      label="Weight"
                      type="number"
                      value={row.weight}
                      onChange={(event) =>
                        updateRow(row.key, { weight: event.target.value })
                      }
                      size="small"
                      inputProps={{ min: 0, step: "any" }}
                    />
                    <Button color="error" onClick={() => removeRow(row.key)}>
                      Remove
                    </Button>
                  </Box>
                ))}
              </Stack>
              <Stack direction="row" spacing={1}>
                <Button onClick={addRow}>Add template row</Button>
                <Button type="submit" variant="contained" disabled={submitting}>
                  {submitting ? "Creating..." : "Create mix"}
                </Button>
              </Stack>
            </Stack>
          </Box>
        )}
      </Paper>

      {node}
    </Stack>
  );
}