#!/bin/sh
# kcaddyctl.sh - start/stop/status/logs/backup helper behind the user Taskfile tasks.
# Layout: $KCADDY_HOME/{bin,config,data,logs}. POSIX sh.
set -eu

HOME_DIR="${KCADDY_HOME:-/opt/kcaddy}"
BIN="$HOME_DIR/bin/kcaddy"
PIDFILE="$HOME_DIR/data/kcaddy.pid"
LOGFILE="$HOME_DIR/logs/kcaddy.log"
UNIT_PATH="${KCADDY_UNIT_PATH:-/etc/systemd/system/kcaddy.service}"

die() { printf 'kcaddyctl: %s\n' "$*" >&2; exit 1; }

have_unit() { command -v systemctl >/dev/null 2>&1 && [ -f "$UNIT_PATH" ]; }
unit_active() { have_unit && systemctl is-active --quiet kcaddy 2>/dev/null; }

sctl() {
  if [ "$(id -u)" = 0 ]; then systemctl "$@"; else sudo systemctl "$@"; fi
}

resolve() { readlink -f "$1" 2>/dev/null || printf '%s' "$1"; }

# Prints the pid only when it is alive and its /proc exe is the kcaddy binary.
valid_pid() {
  [ -f "$PIDFILE" ] || return 1
  _p="$(cat "$PIDFILE" 2>/dev/null || true)"
  case "$_p" in '' | *[!0-9]*) return 1 ;; esac
  kill -0 "$_p" 2>/dev/null || return 1
  [ -e "$BIN" ] || return 1
  [ "$(readlink "/proc/$_p/exe" 2>/dev/null || true)" = "$(resolve "$BIN")" ] || return 1
  printf '%s' "$_p"
}

cmd_start() {
  if have_unit; then sctl start kcaddy; echo "kcaddy service started"; return 0; fi
  [ -x "$BIN" ] || die "binary not found: $BIN (run: task install:wizard)"
  if _p="$(valid_pid)"; then echo "kcaddy already running (pid $_p)"; return 0; fi
  mkdir -p "$HOME_DIR/data" "$HOME_DIR/logs"
  rm -f "$PIDFILE"
  (cd "$HOME_DIR" && KCADDY_HOME="$HOME_DIR" nohup "$BIN" mgt serve >>"$LOGFILE" 2>&1 </dev/null &
    echo $! >"$PIDFILE")
  sleep 1
  _p="$(valid_pid)" || die "kcaddy did not stay up; see $LOGFILE"
  echo "kcaddy started (pid $_p), log $LOGFILE"
}

cmd_stop() {
  if have_unit; then sctl stop kcaddy; echo "kcaddy service stopped"; return 0; fi
  [ -f "$PIDFILE" ] || { echo "kcaddy not running (no pidfile)"; return 0; }
  if ! _p="$(valid_pid)"; then
    echo "kcaddy not running; pidfile is stale or does not point at $BIN - not killing, removing pidfile" >&2
    rm -f "$PIDFILE"
    return 0
  fi
  kill "$_p"
  _i=0
  while kill -0 "$_p" 2>/dev/null && [ "$_i" -lt 20 ]; do sleep 0.5; _i=$((_i + 1)); done
  kill -0 "$_p" 2>/dev/null && die "pid $_p did not exit after SIGTERM"
  rm -f "$PIDFILE"
  echo "kcaddy stopped"
}

cmd_status() {
  if have_unit; then
    echo "systemd: $(systemctl is-active kcaddy 2>/dev/null || true)"
  elif _p="$(valid_pid)"; then echo "process: running (pid $_p)"
  else echo "process: not running"; fi
  if [ -x "$BIN" ]; then "$BIN" version || true; else echo "binary not found: $BIN"; fi
  if command -v curl >/dev/null 2>&1; then
    if curl -sf --max-time 3 "http://127.0.0.1:${KCADDY_MGT_PORT:-7770}/readyz" >/dev/null 2>&1; then
      echo "readyz: ok"
    else echo "readyz: unreachable"; fi
  fi
}

cmd_logs() {
  if unit_active; then exec journalctl -u kcaddy -f; fi
  [ -f "$LOGFILE" ] || die "no log file: $LOGFILE"
  exec tail -F "$LOGFILE"
}

cmd_backup() {
  [ -d "$HOME_DIR/config" ] || [ -d "$HOME_DIR/data" ] || die "nothing to back up under $HOME_DIR"
  umask 077
  mkdir -p "$HOME_DIR/backups"
  _out="$HOME_DIR/backups/kcaddy-$(date -u +%Y%m%dT%H%M%SZ).tar.gz"
  [ ! -e "$_out" ] || die "refusing to overwrite $_out"
  _items=""
  for _d in config data; do [ -d "$HOME_DIR/$_d" ] && _items="$_items $_d"; done
  # shellcheck disable=SC2086
  tar czf "$_out" -C "$HOME_DIR" $_items
  chmod 600 "$_out"
  echo "backup written: $_out"
}

main() {
  case "${1:-}" in
    start) cmd_start ;;
    stop) cmd_stop ;;
    status) cmd_status ;;
    logs) cmd_logs ;;
    backup) cmd_backup ;;
    *) die "usage: kcaddyctl.sh start|stop|status|logs|backup" ;;
  esac
}

main "$@"
