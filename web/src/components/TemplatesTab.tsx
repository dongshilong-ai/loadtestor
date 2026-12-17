import { useEffect, useState, type FormEvent } from "react";
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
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
import type { Template } from "../types";
import { errorMessage, useNotifier } from "../notify";
import { renderSOH } from "../format";

const PROTOCOLS = ["fix", "lme"];

interface SampleState {
  open: boolean;
  title: string;
  text: string;
  isError: boolean;
}

const EMPTY_SAMPLE: SampleState = { open: false, title: "", text: "", isError: false };

interface EditState {
  open: boolean;
  id: string;
  name: string;
  protocol: string;
  body: string;
  saving: boolean;
}

const EMPTY_EDIT: EditState = {
  open: false,
  id: "",
  name: "",
  protocol: "fix",
  body: "",
  saving: false,
};

export default function TemplatesTab() {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const [name, setName] = useState("");
  const [protocol, setProtocol] = useState("fix");
  const [body, setBody] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [sample, setSample] = useState<SampleState>(EMPTY_SAMPLE);
  const [edit, setEdit] = useState<EditState>(EMPTY_EDIT);
  const { notify, node } = useNotifier();

  const load = async () => {
    setLoading(true);
    try {
      setTemplates(await api.listTemplates());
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

  const create = async (event: FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      await api.createTemplate({ name: name.trim(), protocol, body });
      setName("");
      setProtocol("fix");
      setBody("");
      notify("Template created");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  const openEdit = (template: Template) => {
    setEdit({
      open: true,
      id: template.id,
      name: template.name,
      protocol: template.protocol,
      body: template.body,
      saving: false,
    });
  };

  const saveEdit = async (event: FormEvent) => {
    event.preventDefault();
    setEdit((current) => ({ ...current, saving: true }));
    try {
      await api.updateTemplate(edit.id, {
        name: edit.name.trim(),
        protocol: edit.protocol,
        body: edit.body,
      });
      setEdit(EMPTY_EDIT);
      notify("Template updated");
      await load();
    } catch (err) {
      setEdit((current) => ({ ...current, saving: false }));
      notify(errorMessage(err), "error");
    }
  };

  const validate = async (template: Template) => {
    try {
      const result = await api.validateTemplate(template.id);
      setSample({
        open: true,
        title: `Sample - ${template.name}`,
        text: renderSOH(result.sample ?? ""),
        isError: false,
      });
    } catch (err) {
      setSample({
        open: true,
        title: `Validation failed - ${template.name}`,
        text: errorMessage(err),
        isError: true,
      });
    }
  };

  const remove = async (template: Template) => {
    if (!window.confirm(`Delete template "${template.name}"?`)) return;
    try {
      await api.deleteTemplate(template.id);
      notify("Template deleted");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <Stack spacing={3}>
      <Paper variant="outlined">
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 2 }}>
          <Typography variant="h6" sx={{ flexGrow: 1 }}>
            Templates
          </Typography>
          {loading && <CircularProgress size={22} />}
        </Box>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Protocol</TableCell>
              <TableCell>Body</TableCell>
              <TableCell align="right">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {templates.map((template) => (
              <TableRow key={template.id} hover>
                <TableCell sx={{ whiteSpace: "nowrap" }}>{template.name}</TableCell>
                <TableCell>{template.protocol}</TableCell>
                <TableCell>
                  <Box
                    component="span"
                    sx={{
                      display: "block",
                      maxWidth: 480,
                      fontFamily: "monospace",
                      fontSize: 12,
                      whiteSpace: "pre-wrap",
                      wordBreak: "break-all",
                    }}
                  >
                    {renderSOH(template.body)}
                  </Box>
                </TableCell>
                <TableCell align="right" sx={{ whiteSpace: "nowrap" }}>
                  <Button size="small" onClick={() => openEdit(template)}>
                    Edit
                  </Button>
                  <Button size="small" onClick={() => void validate(template)}>
                    Validate
                  </Button>
                  <Button
                    size="small"
                    color="error"
                    onClick={() => void remove(template)}
                  >
                    Delete
                  </Button>
                </TableCell>
              </TableRow>
            ))}
            {!loading && templates.length === 0 && (
              <TableRow>
                <TableCell colSpan={4}>
                  <Typography color="text.secondary">No templates yet.</Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography variant="h6" gutterBottom>
          New template
        </Typography>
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
            <TextField
              select
              label="Protocol"
              value={protocol}
              onChange={(event) => setProtocol(event.target.value)}
              fullWidth
              size="small"
            >
              {PROTOCOLS.map((value) => (
                <MenuItem key={value} value={value}>
                  {value}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              label="Body"
              value={body}
              onChange={(event) => setBody(event.target.value)}
              required
              fullWidth
              multiline
              minRows={5}
              placeholder="35=D|11=ORD{ClOrdID}|55={Symbol}|"
              InputProps={{ sx: { fontFamily: "monospace" } }}
              helperText='FIX fields are separated by SOH (shown as "|" here). Enter the body as-is; SOH characters are not auto-converted.'
            />
            <Box>
              <Button type="submit" variant="contained" disabled={submitting}>
                {submitting ? "Creating..." : "Create template"}
              </Button>
            </Box>
          </Stack>
        </Box>
      </Paper>

      <Dialog
        open={edit.open}
        onClose={() => setEdit(EMPTY_EDIT)}
        maxWidth="md"
        fullWidth
      >
        <Box component="form" onSubmit={saveEdit}>
          <DialogTitle>Edit template</DialogTitle>
          <DialogContent>
            <Stack spacing={2} sx={{ mt: 1 }}>
              <TextField
                label="Name"
                value={edit.name}
                onChange={(event) =>
                  setEdit((current) => ({ ...current, name: event.target.value }))
                }
                required
                fullWidth
                size="small"
              />
              <TextField
                select
                label="Protocol"
                value={edit.protocol}
                onChange={(event) =>
                  setEdit((current) => ({ ...current, protocol: event.target.value }))
                }
                fullWidth
                size="small"
              >
                {PROTOCOLS.map((value) => (
                  <MenuItem key={value} value={value}>
                    {value}
                  </MenuItem>
                ))}
              </TextField>
              <TextField
                label="Body"
                value={edit.body}
                onChange={(event) =>
                  setEdit((current) => ({ ...current, body: event.target.value }))
                }
                required
                fullWidth
                multiline
                minRows={6}
                InputProps={{ sx: { fontFamily: "monospace" } }}
                helperText='FIX fields are separated by SOH (shown as "|" here).'
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setEdit(EMPTY_EDIT)}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={edit.saving}>
              {edit.saving ? "Saving..." : "Save"}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>

      <Dialog
        open={sample.open}
        onClose={() => setSample(EMPTY_SAMPLE)}
        maxWidth="md"
        fullWidth
      >
        <DialogTitle>{sample.title}</DialogTitle>
        <DialogContent>
          {sample.isError ? (
            <Alert severity="error">{sample.text}</Alert>
          ) : (
            <Box
              component="pre"
              sx={{
                m: 0,
                p: 2,
                bgcolor: "grey.100",
                borderRadius: 1,
                fontFamily: "monospace",
                fontSize: 13,
                whiteSpace: "pre-wrap",
                wordBreak: "break-all",
              }}
            >
              {sample.text}
            </Box>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setSample(EMPTY_SAMPLE)}>Close</Button>
        </DialogActions>
      </Dialog>

      {node}
    </Stack>
  );
}