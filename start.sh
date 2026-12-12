#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LOG_DIR="$ROOT/logs"
RUN_DIR="$ROOT/.run"
mkdir -p "$LOG_DIR" "$RUN_DIR"

pid_file() { printf '%s/%s.pid' "$RUN_DIR" "$1"; }
is_running() {
  local file pid
  file="$(pid_file "$1")"
  [[ -f "$file" ]] || return 1
  pid="$(cat "$file")"
  [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null
}
stop_service() {
  local name="$1" file pid
  file="$(pid_file "$name")"
  [[ -f "$file" ]] || return 0
  pid="$(cat "$file")"
  if [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    printf 'Stopped %-12s PID %s\n' "$name" "$pid"
  fi
  rm -f "$file"
}
stop_all() {
  stop_service frontend
  stop_service admin
  stop_service backend
}
show_status() {
  local name
  for name in backend admin frontend; do
    if is_running "$name"; then
      printf '%-12s running (PID %s)\n' "$name" "$(cat "$(pid_file "$name")")"
    else
      printf '%-12s stopped\n' "$name"
    fi
  done
}
log_action() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*" | tee -a "$LOG_DIR/start.log"
}
clear_port() {
  local port="$1" pids pid attempt
  pids="$(lsof -nP -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null || true)"
  [[ -n "$pids" ]] || return 0
  log_action "Stopping listeners on port $port: $(echo "$pids" | tr '\n' ' ')"
  while IFS= read -r pid; do
    [[ "$pid" =~ ^[0-9]+$ ]] && kill -TERM "$pid" 2>/dev/null || true
  done <<< "$pids"
  for attempt in {1..20}; do
    if ! lsof -nP -tiTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then return 0; fi
    sleep 0.25
  done
  pids="$(lsof -nP -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null || true)"
  if [[ -n "$pids" ]]; then
    log_action "Force stopping remaining listeners on port $port: $(echo "$pids" | tr '\n' ' ')"
    while IFS= read -r pid; do
      [[ "$pid" =~ ^[0-9]+$ ]] && kill -KILL "$pid" 2>/dev/null || true
    done <<< "$pids"
  fi
  if lsof -nP -tiTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
    echo "Port $port could not be released." >&2
    exit 1
  fi
}
install_if_needed() {
  local name="$1" dir="$2" log="$3"
  [[ -x "$dir/node_modules/.bin/$name" ]] && return 0
  printf 'Installing dependencies in %s...\n' "$dir"
  printf '\n[%s] npm ci\n' "$(date '+%Y-%m-%d %H:%M:%S')" >> "$log"
  if ! (cd "$dir" && npm ci --cache "$RUN_DIR/npm-cache" >> "$log" 2>&1); then
    printf 'Dependency installation failed. See %s\n' "$log" >&2
    tail -n 15 "$log" >&2
    exit 1
  fi
}
start_service() {
  local name="$1" dir="$2" log="$3"
  shift 3
  printf '\n[%s] starting %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$name" >> "$log"
  (
    cd "$dir"
    nohup "$@" >> "$log" 2>&1 < /dev/null &
    echo $! > "$(pid_file "$name")"
  )
  sleep 2
  if [[ "$name" == frontend ]]; then
    # Astro's CLI detaches a dev-server child and exits after startup.
    local listener
    listener="$(lsof -nP -tiTCP:4900 -sTCP:LISTEN 2>/dev/null | head -n 1 || true)"
    [[ -n "$listener" ]] && printf '%s\n' "$listener" > "$(pid_file "$name")"
  fi
  if ! is_running "$name"; then
    printf '%s failed to start. See %s\n' "$name" "$log" >&2
    tail -n 15 "$log" >&2
    stop_all
    exit 1
  fi
}

case "${1:-start}" in
  stop) stop_all; exit 0 ;;
  status) show_status; exit 0 ;;
  start) ;;
  *) echo 'Usage: ./start.sh [start|stop|status]' >&2; exit 2 ;;
esac

if [[ ! -f "$ROOT/backend/.env" && -z "${MYSQL_DSN:-}" ]]; then
  echo 'Missing backend/.env (or MYSQL_DSN in the environment). Configure it from backend/.env.example first.' >&2
  exit 1
fi
for required_command in go npm lsof; do
  command -v "$required_command" >/dev/null 2>&1 || { echo "Missing command: $required_command" >&2; exit 1; }
done

backend_port="${APP_PORT:-$(awk -F= '$1 == "APP_PORT" {print $2; exit}' "$ROOT/backend/.env" 2>/dev/null || true)}"
backend_port="${backend_port:-8070}"
export APP_PORT="$backend_port"

install_if_needed vite "$ROOT/backend/web" "$LOG_DIR/admin-install.log"
install_if_needed astro "$ROOT/frontend" "$LOG_DIR/frontend-install.log"
printf '\n[%s] go build\n' "$(date '+%Y-%m-%d %H:%M:%S')" >> "$LOG_DIR/backend-build.log"
if ! (cd "$ROOT/backend" && GOCACHE="$RUN_DIR/go-cache" go build -o "$RUN_DIR/backend-server.next" ./cmd/server >> "$LOG_DIR/backend-build.log" 2>&1); then
  echo "Backend build failed. See $LOG_DIR/backend-build.log" >&2
  tail -n 15 "$LOG_DIR/backend-build.log" >&2
  exit 1
fi

stop_all
for port in "$backend_port" 5900 4900; do clear_port "$port"; done
mv "$RUN_DIR/backend-server.next" "$RUN_DIR/backend-server"

start_service backend "$ROOT/backend" "$LOG_DIR/backend.log" "$RUN_DIR/backend-server"
start_service admin "$ROOT/backend/web" "$LOG_DIR/admin.log" "$ROOT/backend/web/node_modules/.bin/vite" --host 127.0.0.1 --port 5900 --strictPort
export PUBLIC_API_BASE="http://127.0.0.1:$backend_port"
export BUILD_API_BASE="http://127.0.0.1:$backend_port"
start_service frontend "$ROOT/frontend" "$LOG_DIR/frontend.log" "$ROOT/frontend/node_modules/.bin/astro" dev --host 127.0.0.1 --port 4900 --strictPort

printf 'Started: backend http://127.0.0.1:%s, admin http://127.0.0.1:5900, frontend http://127.0.0.1:4900\n' "$backend_port"
printf 'Logs: %s/{backend,admin,frontend}.log\n' "$LOG_DIR"
echo 'Use ./start.sh status or ./start.sh stop to manage these processes.'
