import { Chip, type ChipProps } from "@mui/material";

export type ChipColor =
  | "default"
  | "primary"
  | "secondary"
  | "error"
  | "info"
  | "success"
  | "warning";

export function stateColor(state: string): ChipColor {
  switch (state) {
    case "PENDING":
      return "default";
    case "RUNNING":
      return "primary";
    case "PARSING":
      return "info";
    case "FINALIZING":
      return "warning";
    case "COMPLETED":
      return "success";
    case "FAILED":
      return "error";
    case "STOPPED":
      return "secondary";
    default:
      return "default";
  }
}

export function levelColor(level: string): ChipColor {
  switch (level.toUpperCase()) {
    case "ERROR":
      return "error";
    case "WARN":
    case "WARNING":
      return "warning";
    case "INFO":
      return "info";
    default:
      return "default";
  }
}

export default function StateChip({
  state,
  size = "small",
}: {
  state: string;
  size?: ChipProps["size"];
}) {
  return <Chip size={size} label={state} color={stateColor(state)} />;
}