#!/bin/sh
# Capture sidecar: watch the endpoint published by the worker in this pod and
# capture only that endpoint. The worker waits for CAPTURE_READY_FILE before it
# starts sending, so both containers use the same endpoint.
set -eu

: "${CAPTURE_DIR:?CAPTURE_DIR is required}"
: "${CAPTURE_ENDPOINT_FILE:=/run/loadtest/endpoint}"
: "${CAPTURE_READY_FILE:=/run/loadtest/capture-ready}"
: "${ROTATE_MB:=100}"

mkdir -p "$CAPTURE_DIR" "$(dirname "$CAPTURE_ENDPOINT_FILE")" "$(dirname "$CAPTURE_READY_FILE")"

pid=""
current=""

stop_capture() {
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  pid=""
  rm -f "$CAPTURE_READY_FILE"
}

trap 'stop_capture; exit 0' TERM INT

while true; do
  endpoint=""
  if [ -f "$CAPTURE_ENDPOINT_FILE" ]; then
    endpoint=$(tr -d '[:space:]' < "$CAPTURE_ENDPOINT_FILE" 2>/dev/null || true)
  fi

  if [ -z "$endpoint" ]; then
    if [ -n "$current" ]; then
      stop_capture
      current=""
    fi
    sleep 0.2
    continue
  fi

  if [ "$endpoint" != "$current" ]; then
    stop_capture
    current="$endpoint"

    case "$endpoint" in
      \[*\]:*)
        host=${endpoint#\[}
        host=${host%%\]*}
        port=${endpoint##*\]:}
        ;;
      *:*)
        host=${endpoint%%:*}
        port=${endpoint#*:}
        ;;
      *)
        host=$endpoint
        port=""
        ;;
    esac

    if [ -z "$host" ]; then
      echo "sidecar-capture: invalid endpoint '$endpoint'" >&2
      sleep 0.2
      continue
    fi
    if [ -n "$port" ]; then
      filter="(host $host and port $port)"
    else
      filter="host $host"
    fi

    run_prefix="$CAPTURE_DIR/part-$(date +%Y%m%d%H%M%S)-$$"
    echo "sidecar-capture: endpoint=$endpoint filter=$filter -> $run_prefix.pcap" >&2
    tcpdump -i any -nn -s 0 -B 4096 -C "$ROTATE_MB" -w "$run_prefix.pcap" "$filter" &
    pid=$!
    sleep 0.3
    if kill -0 "$pid" 2>/dev/null; then
      printf '%s\n' "$endpoint" > "$CAPTURE_READY_FILE"
      echo "sidecar-capture: ready for $endpoint" >&2
    else
      echo "sidecar-capture: tcpdump failed for endpoint '$endpoint'" >&2
      pid=""
      current=""
    fi
  fi

  sleep 0.2
done