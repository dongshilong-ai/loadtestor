import {
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
} from "react";
import SettingsOutlinedIcon from "@mui/icons-material/SettingsOutlined";
import AddIcon from "@mui/icons-material/Add";
import UploadFileIcon from "@mui/icons-material/UploadFile";
import FactCheckOutlinedIcon from "@mui/icons-material/FactCheckOutlined";
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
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
  Tooltip,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type {
  ImportResult,
  TestAllUsersResult,
  UserTestResult,
  UserTestRow,
  UserTestStep,
  WorkerUser,
  WorkerUserInput,
} from "../types";
import { errorMessage, type NotifyFn, useNotifier } from "../notify";
import { protocolLabel } from "../format";
import type { ChipColor } from "./StateChip";
import SectionHeader from "./SectionHeader";

const PROTOCOLS = ["fix", "bin"];

const CSV_TEMPLATE = `name,endpoint,protocol,password,sender_comp_id,target_comp_id,enabled
fix-user-1,10.0.0.1:9000,fix,secret,SENDER,TARGET,true
bin-user-1,10.0.0.2:9000,bin,pw,,,false`;

function statusMeta(user: WorkerUser): { label: string; color: ChipColor } {
  if (user.in_use_by) return { label: `In use by ${user.in_use_by}`, color: "warning" };
  if (!user.enabled) return { label: "Disabled", color: "default" };
  if (user.status === "AVAILABLE") return { label: "Available", color: "success" };
  if (user.status === "IN_USE") return { label: "In use", color: "warning" };
  return { label: user.status || "Unknown", color: "default" };
}

function stepColor(status: string): ChipColor {
  switch (status) {
    case "ok":
      return "success";
    case "fail":
      return "error";
    case "skipped":
      return "default";
    default:
      return "default";
  }
}

function UserDialog({
  open,
  user,
  onClose,
  onSaved,
  notify,
}: {
  open: boolean;
  user: WorkerUser | null;
  onClose: () => void;
  onSaved: () => Promise<void>;
  notify: NotifyFn;
}) {
  const [name, setName] = useState("");
  const [endpoint, setEndpoint] = useState("");
  const [protocol, setProtocol] = useState("fix");
  const [password, setPassword] = useState("");
  const [senderCompID, setSenderCompID] = useState("");
  const [targetCompID, setTargetCompID] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setName(user?.name ?? "");
    setEndpoint(user?.endpoint ?? "");
    setProtocol(user?.protocol === "bin" ? "bin" : "fix");
    setPassword("");
    setSenderCompID(user?.sender_comp_id ?? "");
    setTargetCompID(user?.target_comp_id ?? "");
    setEnabled(user?.enabled ?? true);
  }, [open, user]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || !endpoint.trim()) {
      notify("Name and endpoint are required", "error");
      return;
    }
    if (!user && !password) {
      notify("Password is required for a new user", "error");
      return;
    }
    const input: WorkerUserInput = {
      name: name.trim(),
      endpoint: endpoint.trim(),
      protocol,
      sender_comp_id: senderCompID.trim(),
      target_comp_id: targetCompID.trim(),
      enabled,
    };
    if (password) input.password = password;

    setSubmitting(true);
    try {
      if (user) {
        await api.updateUser(user.id, input);
        notify("User saved");
      } else {
        await api.createUser(input);
        notify("User created");
      }
      await onSaved();
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <Box component="form" onSubmit={submit}>
        <DialogTitle>{user ? "Edit worker user" : "New worker user"}</DialogTitle>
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
              label="Endpoint"
              value={endpoint}
              onChange={(event) => setEndpoint(event.target.value)}
              size="small"
              required
              fullWidth
              placeholder="10.0.0.1:9000"
              helperText="host:port"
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
              label="Password"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              size="small"
              fullWidth
              required={!user}
              placeholder={user ? "leave blank to keep" : ""}
              helperText={
                user
                  ? "Leave blank to keep the existing password."
                  : "Stored securely; never shown again."
              }
            />
            <Stack direction={{ xs: "column", sm: "row" }} spacing={2}>
              <TextField
                label="SenderCompId"
                value={senderCompID}
                onChange={(event) => setSenderCompID(event.target.value)}
                size="small"
                fullWidth
                helperText="Needed for FIX logon test"
              />
              <TextField
                label="TargetCompId"
                value={targetCompID}
                onChange={(event) => setTargetCompID(event.target.value)}
                size="small"
                fullWidth
                helperText="Needed for FIX logon test"
              />
            </Stack>
            <FormControlLabel
              control={
                <Checkbox
                  checked={enabled}
                  onChange={(event) => setEnabled(event.target.checked)}
                />
              }
              label="Enabled"
            />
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

function TestResultDialog({
  open,
  user,
  result,
  onClose,
}: {
  open: boolean;
  user: WorkerUser | null;
  result: UserTestResult | null;
  onClose: () => void;
}) {
  return (
    <Dialog open={open} onClose={onClose} maxWidth="sm" fullWidth>
      <DialogTitle>Validation{user ? ` - ${user.name}` : ""}</DialogTitle>
      <DialogContent>
        {result && (
          <Stack spacing={2}>
            <Alert severity={result.ok ? "success" : "error"}>
              {result.ok ? "All checks passed" : "One or more checks failed"}
            </Alert>
            <Stack spacing={1.5}>
              {result.steps.map((step) => (
                <Paper
                  key={step.name}
                  variant="outlined"
                  sx={{ p: 1.5, borderRadius: 2 }}
                >
                  <Stack direction="row" alignItems="center" spacing={1}>
                    <Typography fontWeight={600} sx={{ flexGrow: 1 }}>
                      {step.name}
                    </Typography>
                    <Chip
                      size="small"
                      label={step.status}
                      color={stepColor(step.status)}
                    />
                  </Stack>
                  <Typography variant="body2" color="text.secondary">
                    {step.detail}
                  </Typography>
                </Paper>
              ))}
            </Stack>
            <Alert severity="info">
              FIX login/logoff are skipped without Sender/Target comp IDs. Binary
              authentication is not configured yet, so its login/logoff may also be
              skipped.
            </Alert>
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}

function StepChip({ step }: { step: UserTestStep | undefined }) {
  if (!step) {
    return <Chip size="small" label="—" variant="outlined" />;
  }
  return (
    <Tooltip title={step.detail || step.status}>
      <Chip size="small" label={step.status} color={stepColor(step.status)} />
    </Tooltip>
  );
}

function TestAllDialog({
  open,
  result,
  onClose,
}: {
  open: boolean;
  result: TestAllUsersResult | null;
  onClose: () => void;
}) {
  const severity =
    !result || result.failed === 0 ? "success" : result.passed === 0 ? "error" : "warning";
  return (
    <Dialog open={open} onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>Test all worker users</DialogTitle>
      <DialogContent>
        {result && (
          <Stack spacing={2}>
            <Alert severity={severity}>
              {result.passed} passed, {result.failed} failed
            </Alert>
            <TableContainer sx={{ maxHeight: 420 }}>
              <Table size="small" stickyHeader>
                <TableHead>
                  <TableRow>
                    <TableCell>User</TableCell>
                    <TableCell>Protocol</TableCell>
                    <TableCell>Connectivity</TableCell>
                    <TableCell>Login</TableCell>
                    <TableCell>Logoff</TableCell>
                    <TableCell>Overall</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {result.results.map((row: UserTestRow) => {
                    const stepFor = (name: string) =>
                      row.steps.find((step) => step.name === name);
                    return (
                      <TableRow key={row.user_id} hover>
                        <TableCell sx={{ fontWeight: 600, whiteSpace: "nowrap" }}>
                          {row.name}
                        </TableCell>
                        <TableCell>
                          <Chip
                            size="small"
                            variant="outlined"
                            label={protocolLabel(row.protocol)}
                            color={row.protocol === "bin" ? "secondary" : "primary"}
                          />
                        </TableCell>
                        <TableCell>
                          <StepChip step={stepFor("Connectivity")} />
                        </TableCell>
                        <TableCell>
                          <StepChip step={stepFor("Login")} />
                        </TableCell>
                        <TableCell>
                          <StepChip step={stepFor("Logoff")} />
                        </TableCell>
                        <TableCell>
                          <Chip
                            size="small"
                            label={row.ok ? "Pass" : "Fail"}
                            color={row.ok ? "success" : "error"}
                          />
                        </TableCell>
                      </TableRow>
                    );
                  })}
                  {result.results.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={6}>
                        <Typography color="text.secondary">No users to test.</Typography>
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </TableContainer>
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
}

export default function SettingsSection() {
  const [users, setUsers] = useState<WorkerUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<WorkerUser | null>(null);
  const [testing, setTesting] = useState(false);
  const [testingAll, setTestingAll] = useState(false);
  const [allOpen, setAllOpen] = useState(false);
  const [allResult, setAllResult] = useState<TestAllUsersResult | null>(null);
  const [testState, setTestState] = useState<{
    open: boolean;
    user: WorkerUser | null;
    result: UserTestResult | null;
  }>({ open: false, user: null, result: null });
  const [importOpen, setImportOpen] = useState(false);
  const [csvText, setCsvText] = useState("");
  const [importing, setImporting] = useState(false);
  const [importResult, setImportResult] = useState<ImportResult | null>(null);
  const [importError, setImportError] = useState("");
  const fileInputRef = useRef<HTMLInputElement>(null);
  const { notify, node } = useNotifier();

  const load = async () => {
    setLoading(true);
    try {
      setUsers(await api.listUsers());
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

  const remove = async (user: WorkerUser) => {
    if (!window.confirm(`Delete worker user "${user.name}"?`)) return;
    try {
      await api.deleteUser(user.id);
      notify("User deleted");
      await load();
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  const test = async (user: WorkerUser) => {
    setTesting(true);
    try {
      const result = await api.testUser(user.id);
      setTestState({ open: true, user, result });
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setTesting(false);
    }
  };

  const testAll = async () => {
    setTestingAll(true);
    try {
      const result = await api.testAllUsers();
      setAllResult(result);
      setAllOpen(true);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setTestingAll(false);
    }
  };

  const closeImport = () => {
    setImportOpen(false);
    setCsvText("");
    setImportResult(null);
    setImportError("");
    if (fileInputRef.current) fileInputRef.current.value = "";
  };

  const openImport = () => {
    setCsvText("");
    setImportResult(null);
    setImportError("");
    setImportOpen(true);
  };

  const onFileChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    try {
      setCsvText(await file.text());
      setImportResult(null);
      setImportError("");
    } catch (err) {
      setImportError(errorMessage(err));
    } finally {
      event.target.value = "";
    }
  };

  const runImport = async () => {
    const csv = csvText.trim();
    if (!csv) return;
    setImporting(true);
    setImportError("");
    setImportResult(null);
    try {
      const result = await api.importUsers(csv);
      setImportResult(result);
      await load();
    } catch (err) {
      setImportError(errorMessage(err));
    } finally {
      setImporting(false);
    }
  };

  return (
    <Box>
      <SectionHeader
        icon={<SettingsOutlinedIcon />}
        title="Settings"
        subtitle="Worker users and credentials for FIX/Binary sessions"
        action={
          <Stack direction="row" spacing={1}>
            <Button
              variant="outlined"
              startIcon={<UploadFileIcon />}
              onClick={openImport}
            >
              Import CSV
            </Button>
            <Button
              variant="contained"
              startIcon={<AddIcon />}
              onClick={() => {
                setEditing(null);
                setDialogOpen(true);
              }}
            >
              New user
            </Button>
          </Stack>
        }
      />

      <Paper elevation={2} sx={{ borderRadius: 2, overflow: "hidden" }}>
        <Box sx={{ p: 2, display: "flex", alignItems: "center", gap: 1 }}>
          <Typography variant="subtitle1" fontWeight={700} sx={{ flexGrow: 1 }}>
            Worker users
          </Typography>
          {loading && <CircularProgress size={18} />}
          {testing && <CircularProgress size={18} />}
          <Button
            size="small"
            variant="outlined"
            startIcon={
              testingAll ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />
            }
            onClick={() => void testAll()}
            disabled={users.length === 0 || testingAll}
          >
            Test all users
          </Button>
        </Box>
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Endpoint</TableCell>
                <TableCell>Protocol</TableCell>
                <TableCell>Status</TableCell>
                <TableCell>Enabled</TableCell>
                <TableCell align="right">Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {users.map((user) => {
                const status = statusMeta(user);
                return (
                  <TableRow key={user.id} hover>
                    <TableCell sx={{ fontWeight: 600, whiteSpace: "nowrap" }}>
                      {user.name}
                    </TableCell>
                    <TableCell sx={{ fontFamily: "monospace", whiteSpace: "nowrap" }}>
                      {user.endpoint}
                    </TableCell>
                    <TableCell>
                      <Chip
                        size="small"
                        label={protocolLabel(user.protocol)}
                        variant="outlined"
                        color={user.protocol === "bin" ? "secondary" : "primary"}
                      />
                    </TableCell>
                    <TableCell>
                      <Chip size="small" label={status.label} color={status.color} />
                    </TableCell>
                    <TableCell>
                      <Chip
                        size="small"
                        label={user.enabled ? "Enabled" : "Disabled"}
                        color={user.enabled ? "success" : "default"}
                        variant={user.enabled ? "filled" : "outlined"}
                      />
                    </TableCell>
                    <TableCell align="right" sx={{ whiteSpace: "nowrap" }}>
                      <Button
                        size="small"
                        onClick={() => {
                          setEditing(user);
                          setDialogOpen(true);
                        }}
                      >
                        Edit
                      </Button>
                      <Button size="small" onClick={() => void test(user)}>
                        Test
                      </Button>
                      <Button size="small" color="error" onClick={() => void remove(user)}>
                        Delete
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
              {!loading && users.length === 0 && (
                <TableRow>
                  <TableCell colSpan={6}>
                    <Typography color="text.secondary">
                      No worker users yet. Add one to provide FIX/Binary credentials.
                    </Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
      </Paper>

      <UserDialog
        open={dialogOpen}
        user={editing}
        notify={notify}
        onClose={() => setDialogOpen(false)}
        onSaved={async () => {
          setDialogOpen(false);
          await load();
        }}
      />

      <TestResultDialog
        open={testState.open}
        user={testState.user}
        result={testState.result}
        onClose={() => setTestState({ open: false, user: null, result: null })}
      />

      <TestAllDialog
        open={allOpen}
        result={allResult}
        onClose={() => setAllOpen(false)}
      />

      <Dialog open={importOpen} onClose={closeImport} maxWidth="md" fullWidth>
        <DialogTitle>Import worker users</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <Typography variant="body2" color="text.secondary">
              Paste CSV below or choose a file. Columns are case-insensitive and may be in
              any order when a header row is present.
            </Typography>
            <Typography
              variant="body2"
              sx={{ fontFamily: "monospace", fontSize: 12, wordBreak: "break-all" }}
            >
              name,endpoint,protocol,password,sender_comp_id,target_comp_id,enabled
            </Typography>
            <Box>
              <input
                ref={fileInputRef}
                type="file"
                accept=".csv,text/csv"
                hidden
                onChange={onFileChange}
              />
              <Button
                variant="outlined"
                startIcon={<UploadFileIcon />}
                onClick={() => fileInputRef.current?.click()}
              >
                Choose .csv file
              </Button>
            </Box>
            <TextField
              label="CSV"
              value={csvText}
              onChange={(event) => setCsvText(event.target.value)}
              fullWidth
              multiline
              minRows={8}
              placeholder={CSV_TEMPLATE}
              InputProps={{ sx: { fontFamily: "monospace", fontSize: 13 } }}
            />
            {importError && <Alert severity="error">{importError}</Alert>}
            {importResult && (
              <Alert severity={importResult.failed > 0 ? "warning" : "success"}>
                Imported {importResult.imported} users
                {importResult.failed > 0 ? ` · ${importResult.failed} failed` : ""}.
              </Alert>
            )}
            {importResult && importResult.errors.length > 0 && (
              <TableContainer sx={{ maxHeight: 220 }}>
                <Table size="small" stickyHeader>
                  <TableHead>
                    <TableRow>
                      <TableCell>CSV line</TableCell>
                      <TableCell>Error</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {importResult.errors.map((row) => (
                      <TableRow key={`${row.row}-${row.error}`}>
                        <TableCell sx={{ whiteSpace: "nowrap" }}>{row.row}</TableCell>
                        <TableCell>{row.error}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={closeImport}>Close</Button>
          <Button
            variant="contained"
            onClick={() => void runImport()}
            disabled={importing || csvText.trim() === ""}
          >
            {importing ? "Importing..." : "Import"}
          </Button>
        </DialogActions>
      </Dialog>

      {node}
    </Box>
  );
}