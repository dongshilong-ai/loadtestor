#!/bin/sh
# Capture sidecar entrypoint: sniff traffic to the load-test endpoints into
# rotating pcap files on the shared captures volume.
set -eu

: "${ENDPOINTS:?ENDPOINTS is required (comma-separated host:port)}"
: "${CAPTURE_DIR:?CAPTURE_DIR is required}"
: "${ROTATE_MB:=100}"

mkdir -p "$CAPTURE_DIR"

# Build a tcpdump expression matching any "<host> <port>" endpoint.
filter=""
old_ifs=$IFS
IFS=','
for ep in $ENDPOINTS; do
  ep=$(printf '%s' "$ep" | tr -d '[:space:]')
  [ -n "$ep" ] || continue

  host=${ep%%:*}
  rest=${ep#*:}
  [ -n "$host" ] || continue

  if [ "$rest" = "$ep" ]; then
    term="host $host"
  else
    port=${rest%%:*}
    term="(host $host and port $port)"
  fi

  if [ -z "$filter" ]; then
    filter=$term
  else
    filter="$filter or $term"
  fi
done
IFS=$old_ifs

if [ -z "$filter" ]; then
  echo "sidecar-capture: no valid host:port endpoints in ENDPOINTS='$ENDPOINTS'" >&2
  exit 1
fi

echo "sidecar-capture: filter = $filter" >&2
echo "sidecar-capture: writing to $CAPTURE_DIR/part.pcap (rotate ${ROTATE_MB}MB)" >&2

exec tcpdump -i any -nn -s 0 -B 4096 -C "$ROTATE_MB" -w "$CAPTURE_DIR/part.pcap" "$filter"
