import { useState, type FormEvent } from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { Template } from "../types";
import { errorMessage, type NotifyFn } from "../notify";
import { protocolLabel, renderSOH } from "../format";
import RulesManager from "./RulesManager";

const PROTOCOLS = ["fix", "lme"];

interface SampleState {
  open: boolean;
  title: string;
  text: string;
  isError: boolean;
}

const EMPTY_SAMPLE: SampleState = { open: false, title: "", text: "", isError: false };

export default function TemplateDetail({
  template,
  templates,
  onSaved,
  onDeleted,
  notify,
}: {
  template: Template;
  templates: Template[];
  onSaved: () => Promise<void>;
  onDeleted: () => void;
  notify: NotifyFn;
}) {
  const [name, setName] = useState(template.name);
  const [protocol, setProtocol] = useState(template.protocol);
  const [body, setBody] = useState(template.body);
  const [saving, setSaving] = useState(false);
  const [validating, setValidating] = useState(false);
  const [sample, setSample] = useState<SampleState>(EMPTY_SAMPLE);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    setSaving(true);
    try {
      await api.updateTemplate(template.id, {
        name: name.trim(),
        protocol,
        body,
      });
      notify("Message saved");
      await onSaved();
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSaving(false);
    }
  };

  const validate = async () => {
    setValidating(true);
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
    } finally {
      setValidating(false);
    }
  };

  const remove = async () => {
    if (!window.confirm(`Delete message "${template.name}"?`)) return;
    try {
      await api.deleteTemplate(template.id);
      notify("Message deleted");
      onDeleted();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <Paper elevation={2} sx={{ p: 3, borderRadius: 2 }}>
      <Stack direction="row" alignItems="center" spacing={1.5} sx={{ mb: 2 }}>
        <Box sx={{ flexGrow: 1, minWidth: 0 }}>
          <Typography variant="h6" noWrap>
            {template.name}
          </Typography>
          <Typography variant="caption" color="text.secondary" sx={{ fontFamily: "monospace" }}>
            Template ID: {template.id}
          </Typography>
        </Box>
        <Chip size="small" label={protocolLabel(template.protocol)} variant="outlined" />
        <Button size="small" color="error" onClick={() => void remove()}>
          Delete
        </Button>
      </Stack>

      <Box component="form" onSubmit={save}>
        <Stack spacing={2}>
          <TextField
            label="Name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            size="small"
            required
            fullWidth
          />
          <TextField
            select
            label="Protocol"
            value={protocol}
            onChange={(event) => setProtocol(event.target.value)}
            size="small"
            fullWidth
          >
            {PROTOCOLS.map((value) => (
              <MenuItem key={value} value={value}>
                {protocolLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            label="Body"
            value={body}
            onChange={(event) => setBody(event.target.value)}
            size="small"
            fullWidth
            multiline
            minRows={6}
            required
            InputProps={{ sx: { fontFamily: "monospace" } }}
            helperText='FIX fields use SOH separators (shown as "|" in listings).'
          />
          <Stack direction="row" spacing={1}>
            <Button type="submit" variant="contained" disabled={saving}>
              {saving ? "Saving..." : "Save message"}
            </Button>
            <Button
              variant="outlined"
              onClick={() => void validate()}
              disabled={validating}
            >
              {validating ? "Validating..." : "Validate"}
            </Button>
          </Stack>
        </Stack>
      </Box>

      <Divider sx={{ my: 3 }} />

      <RulesManager templateId={template.id} templates={templates} notify={notify} />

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
                borderRadius: 2,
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
    </Paper>
  );
}