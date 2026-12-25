#!/usr/bin/env bash
# The stack contract: tests/mcp_contract.py on a test stack, over stdio and then over HTTP.
#
#   scripts/stack-contract.sh
#
# It builds the two images, starts the 3 containers of the test stack, runs the contract test
# over stdio into the stack (docker exec -i <stack>-api horus mcp), runs it again over HTTP to
# /mcp of horus-api, and stops the stack with its volume. The fake ComfyUI of the test is the
# ComfyUI of the stack. docs/mcp.md ("The contract test on the stack") gives the details.
# scripts/check.sh journey runs this script, and so does the CI job stack-contract.
#
# It needs go, docker with compose, and a Python with the packages of tests/requirements.txt.
# Without such a Python, it makes a venv in .scratch/check-venv (Python 3.12 when the machine
# has it). HORUS_CHECK_PYTHON names another Python.
#
# The settings, each with its default:
#   HORUS_STACK         horus_test   the name of the test stack. The script refuses a stack that already runs.
#   HORUS_API_PORT      18190        the main listener of horus-api on 127.0.0.1
#   HORUS_API_LAN_PORT  18191        the LAN listener of horus-api on 127.0.0.1
#   HORUS_CHECK_COMFY_PORT 18188     the port of the fake ComfyUI on the host
# Exit code 0 only when both runs end with "contract: 45 of 45 passed".
set -eu -o pipefail

cd "$(dirname "$0")/.."

export HORUS_STACK="${HORUS_STACK:-horus_test}"
export HORUS_API_PORT="${HORUS_API_PORT:-18190}"
export HORUS_API_LAN_PORT="${HORUS_API_LAN_PORT:-18191}"
comfy_port="${HORUS_CHECK_COMFY_PORT:-18188}"
# The fake ComfyUI listens on 0.0.0.0 of the host. A container reaches it at host.docker.internal
# (extra_hosts: host-gateway in compose.yaml). A fake on 127.0.0.1 only is not reachable from a
# container on Linux.
export HORUS_COMFYUI_URL="http://host.docker.internal:$comfy_port"
# The checks of the time limit need a short limit.
export HORUS_GENERATE_TIMEOUT="12"
want="contract: 45 of 45 passed"

for program in go docker; do
  command -v "$program" >/dev/null 2>&1 || { echo "error: the program $program is not on the PATH"; exit 1; }
done
docker compose version >/dev/null 2>&1 || { echo "error: docker has no compose command"; exit 1; }
if [ -n "$(docker ps -a -q --filter "name=^${HORUS_STACK}-(db|worker|api)$")" ]; then
  echo "error: the stack $HORUS_STACK already has containers: stop it, or set HORUS_STACK to another name"
  exit 1
fi

# The Python of the contract test.
has_packages() { "$1" -c 'import mcp, httpx2' >/dev/null 2>&1; }
py=""
for candidate in "${HORUS_CHECK_PYTHON:-}" .scratch/check-venv/bin/python python3.12 python3 python; do
  if [ -n "$candidate" ] && has_packages "$candidate"; then py="$candidate"; break; fi
done
if [ -z "$py" ]; then
  base=""
  for candidate in python3.12 python3 python; do
    if command -v "$candidate" >/dev/null 2>&1; then base="$candidate"; break; fi
  done
  [ -n "$base" ] || { echo "error: the program python3 is not on the PATH"; exit 1; }
  echo "no Python has the packages of tests/requirements.txt: $base makes the venv .scratch/check-venv"
  "$base" -m venv .scratch/check-venv
  .scratch/check-venv/bin/python -m pip install --quiet -r tests/requirements.txt
  py=.scratch/check-venv/bin/python
  has_packages "$py" || { echo "error: the venv .scratch/check-venv has no package mcp"; exit 1; }
fi
echo "the Python of the contract test: $py"

work="$(mktemp -d)"
shared="$work/shared"
mkdir -p "$shared" "$work/models" "$work/workflows" "$work/bin"
# The container user (uid 10001) writes the PNG files into the shared folder, and deletes model
# files in the models folder of the test. The contract test writes its stand-in model files and
# its two workflows into the two empty test folders: the stack mounts them as HORUS_MODELS_DIR
# (horus stack-mounts) and HORUS_WORKFLOWS_DIR (tests/stack-sandbox.yaml).
chmod 755 "$work"
chmod 777 "$shared" "$work/models"
export HORUS_TEST_WORKFLOWS_DIR="$work/workflows"
# A new password and a new bearer token of /mcp for each run. They are only in the environment.
HORUS_DB_PASSWORD="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
HORUS_API_TOKEN="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
export HORUS_DB_PASSWORD HORUS_API_TOKEN
if [ -n "${GITHUB_ACTIONS:-}" ]; then
  echo "::add-mask::$HORUS_DB_PASSWORD"
  echo "::add-mask::$HORUS_API_TOKEN"
fi

compose() {
  docker compose -p "$HORUS_STACK" -f compose.yaml -f "$work/override.yaml" -f tests/stack-sandbox.yaml "$@"
}

started=0
finish() {
  code=$?
  if [ "$started" = 1 ]; then
    if [ "$code" != 0 ]; then
      echo "-- the logs of the stack"
      compose logs --no-color --tail 80 || true
    fi
    compose down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  # The container user owns the files that it wrote: a container removes them.
  docker run --rm -v "$work:/work" postgres:18.6 sh -c 'rm -rf /work/shared/* /work/models/*' >/dev/null 2>&1 || true
  rm -rf "$work" 2>/dev/null || true
  exit "$code"
}
trap finish EXIT

go build -o "$work/bin/" ./cmd/horus
HORUS_SHARED_DIRS="$shared=/shared/ci" HORUS_MODELS_DIR="$work/models" "$work/bin/horus" stack-mounts -o "$work/override.yaml"

echo "-- build the images and start the 3 containers of the stack $HORUS_STACK"
started=1
compose up -d --build

echo "-- the contract test over stdio into the stack"
# The test starts its fake ComfyUI, and waits until horus ready exits 0 (the 4 dependencies are up).
"$py" tests/mcp_contract.py --stack "$HORUS_STACK" --port "$comfy_port" --listen 0.0.0.0 --shared-dir "$shared" \
  --models-dir "$work/models" --workflows-dir "$work/workflows" | tee "$work/stdio.log"
grep -q "$want" "$work/stdio.log" || { echo "error: the run over stdio has no line: $want"; exit 1; }

echo "-- the contract test over HTTP to /mcp of the stack"
# The same checks over Streamable HTTP, with the token of HORUS_API_TOKEN in the environment of the test.
"$py" tests/mcp_contract.py --stack "$HORUS_STACK" --http "http://127.0.0.1:$HORUS_API_PORT/mcp" --port "$comfy_port" --listen 0.0.0.0 \
  --shared-dir "$shared" --models-dir "$work/models" --workflows-dir "$work/workflows" | tee "$work/http.log"
grep -q "$want" "$work/http.log" || { echo "error: the run over HTTP has no line: $want"; exit 1; }

echo "stack contract: both runs passed"
