import { useEffect, useMemo, useState } from "react";
import {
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
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from "@mui/material";
import { api } from "../api";
import type { PreviewMessage } from "../types";
import { errorMessage, type NotifyFn } from "../notify";
import { renderSOH } from "../format";

export default function PlanPreview({
  planId,
  notify,
}: {
  planId: string;
  notify: NotifyFn;
}) {
  const [messages, setMessages] = useState<PreviewMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [count, setCount] = useState(12);
  const [seed, setSeed] = useState("42");

  const load = async (nextCount = count, nextSeed = Number(seed) || 0) => {
    setLoading(true);
    try {
      const res = await api.previewPlan(planId, {
        count: nextCount,
        start_index: 0,
        seed: nextSeed,
      });
      setMessages(res.messages);
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    setCount(12);
    setSeed("42");
    void load(12, 42);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planId]);

  // Map a ClOrdID to the first message index that produced it, so a
  // referencing row can point back to the order it cancels/amends.
  const clordIndex = useMemo(() => {
    const map = new Map<string, number>();
    for (const message of messages) {
      if (message.clord_id && !map.has(message.clord_id)) {
        map.set(message.clord_id, message.index);
      }
    }
    return map;
  }, [messages]);

  return (
    <Box>
      <Stack
        direction="row"
        alignItems="center"
        spacing={1}
        flexWrap="wrap"
        useFlexGap
        sx={{ mb: 1 }}
      >
        <Box sx={{ flexGrow: 1, minWidth: 180 }}>
          <Typography variant="subtitle1" fontWeight={700}>
            Lifecycle preview
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Consecutive messages from the message mix; Cancel/Amend resolve OrigClOrdID to an
            earlier New order&apos;s ClOrdID.
          </Typography>
        </Box>
        <TextField
          select
          size="small"
          label="Messages"
          value={count}
          onChange={(event) => setCount(Number(event.target.value))}
          sx={{ width: 110 }}
        >
          {[8, 12, 20, 30, 50].map((value) => (
            <MenuItem key={value} value={value}>
              {value}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          size="small"
          label="Seed"
          type="number"
          value={seed}
          onChange={(event) => setSeed(event.target.value)}
          sx={{ width: 110 }}
        />
        <Button variant="outlined" onClick={() => void load()} disabled={loading}>
          {loading ? "Rendering..." : "Regenerate"}
        </Button>
      </Stack>

      <Paper variant="outlined" sx={{ borderRadius: 2, overflow: "hidden" }}>
        <TableContainer>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>#</TableCell>
                <TableCell>Message</TableCell>
                <TableCell>ClOrdID</TableCell>
                <TableCell>OrigClOrdID</TableCell>
                <TableCell>Message</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {messages.map((message) => {
                const refIndex = message.orig_clord_id
                  ? clordIndex.get(message.orig_clord_id)
                  : undefined;
                return (
                  <TableRow key={message.index} hover>
                    <TableCell sx={{ color: "text.secondary" }}>{message.index}</TableCell>
                    <TableCell>
                      <Chip size="small" variant="outlined" label={message.template_name} />
                    </TableCell>
                    <TableCell>
                      <Box component="code" sx={{ fontSize: 12 }}>
                        {message.clord_id || "—"}
                      </Box>
                    </TableCell>
                    <TableCell>
                      {message.orig_clord_id ? (
                        <Stack direction="row" spacing={0.5} alignItems="center">
                          <Box component="code" sx={{ fontSize: 12 }}>
                            {message.orig_clord_id}
                          </Box>
                          {refIndex !== undefined && refIndex < message.index ? (
                            <Chip
                              size="small"
                              color="primary"
                              label={`← #${refIndex}`}
                              variant="outlined"
                            />
                          ) : (
                            <Chip size="small" label="earlier" variant="outlined" />
                          )}
                        </Stack>
                      ) : (
                        "—"
                      )}
                    </TableCell>
                    <TableCell>
                      <Box
                        component="code"
                        sx={{ fontSize: 12, whiteSpace: "nowrap" }}
                      >
                        {renderSOH(message.raw)}
                      </Box>
                    </TableCell>
                  </TableRow>
                );
              })}
              {!loading && messages.length === 0 && (
                <TableRow>
                  <TableCell colSpan={5}>
                    <Typography color="text.secondary">No messages to preview.</Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
        {loading && messages.length > 0 && (
          <Box sx={{ p: 1, display: "flex", justifyContent: "center" }}>
            <CircularProgress size={16} />
          </Box>
        )}
      </Paper>
    </Box>
  );
}