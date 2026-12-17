import { useEffect, useState, type FormEvent } from "react";
import DescriptionOutlinedIcon from "@mui/icons-material/DescriptionOutlined";
import AddIcon from "@mui/icons-material/Add";
import {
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
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { Template } from "../types";
import { errorMessage, useNotifier } from "../notify";
import SectionHeader from "./SectionHeader";
import TemplateDetail from "./TemplateDetail";

const PROTOCOLS = ["fix", "lme"];

export default function TemplatesSection({
  selectedTemplateId,
  onSelectTemplate,
}: {
  selectedTemplateId: string;
  onSelectTemplate: (id: string) => void;
}) {
  const [templates, setTemplates] = useState<Template[]>([]);
  const [loading, setLoading] = useState(true);
  const { notify, node } = useNotifier();

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [protocol, setProtocol] = useState("fix");
  const [body, setBody] = useState("");
  const [submitting, setSubmitting] = useState(false);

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

  const selected = templates.find((item) => item.id === selectedTemplateId) ?? templates[0];

  const create = async (event: FormEvent) => {
    event.preventDefault();
    setSubmitting(true);
    try {
      const created = await api.createTemplate({ name: name.trim(), protocol, body });
      setCreateOpen(false);
      setName("");
      setProtocol("fix");
      setBody("");
      notify("Template created");
      await load();
      onSelectTemplate(created.id);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Box>
      <SectionHeader
        icon={<DescriptionOutlinedIcon />}
        title="Templates"
        subtitle="Message templates and the rules that populate their fields."
        action={
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={() => setCreateOpen(true)}
          >
            New template
          </Button>
        }
      />

      <Box
        sx={{
          display: "grid",
          gap: 3,
          gridTemplateColumns: { xs: "1fr", lg: "380px minmax(0, 1fr)" },
          alignItems: "start",
        }}
      >
        <Paper elevation={2} sx={{ borderRadius: 3, overflow: "hidden" }}>
          <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 1 }}>
            <Typography variant="subtitle1" fontWeight={700} sx={{ flexGrow: 1 }}>
              All templates
            </Typography>
            {loading && <CircularProgress size={18} />}
          </Box>
          <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Protocol</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {templates.map((template) => (
                <TableRow
                  key={template.id}
                  hover
                  selected={selected?.id === template.id}
                  onClick={() => onSelectTemplate(template.id)}
                  tabIndex={0}
                  onKeyDown={(event) => {
                    if (event.target !== event.currentTarget) return;
                    if (event.key === "Enter" || event.key === " ") {
                      event.preventDefault();
                      onSelectTemplate(template.id);
                    }
                  }}
                  sx={{ cursor: "pointer" }}
                >
                  <TableCell sx={{ fontWeight: 600 }}>{template.name}</TableCell>
                  <TableCell>{template.protocol}</TableCell>
                </TableRow>
              ))}
              {!loading && templates.length === 0 && (
                <TableRow>
                  <TableCell colSpan={2}>
                    <Typography color="text.secondary">No templates yet.</Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
          </TableContainer>
        </Paper>

        {selected ? (
          <TemplateDetail
            key={selected.id}
            template={selected}
            notify={notify}
            onSaved={load}
            onDeleted={() => {
              onSelectTemplate("");
              void load();
            }}
          />
        ) : (
          <Paper variant="outlined" sx={{ p: 4, borderRadius: 3 }}>
            <Typography color="text.secondary">
              Create a template to get started.
            </Typography>
          </Paper>
        )}
      </Box>

      <Dialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        maxWidth="sm"
        fullWidth
      >
        <Box component="form" onSubmit={create}>
          <DialogTitle>New template</DialogTitle>
          <DialogContent>
            <Stack spacing={2} sx={{ mt: 1 }}>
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
                    {value}
                  </MenuItem>
                ))}
              </TextField>
              <TextField
                label="Body"
                value={body}
                onChange={(event) => setBody(event.target.value)}
                size="small"
                required
                fullWidth
                multiline
                minRows={5}
                placeholder="35=D|11=ORD{ClOrdID}|55={Symbol}|"
                InputProps={{ sx: { fontFamily: "monospace" } }}
                helperText="Use | to display SOH separators; store them as SOH in the body."
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button type="submit" variant="contained" disabled={submitting}>
              {submitting ? "Creating..." : "Create"}
            </Button>
          </DialogActions>
        </Box>
      </Dialog>

      {node}
    </Box>
  );
}