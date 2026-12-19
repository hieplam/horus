#!/usr/bin/env bash
# The check command of horus. One command for each tier:
#
#   scripts/check.sh fast                      lint-public, gofmt, go vet, go test ./...
#   scripts/check.sh journey                   a throwaway Postgres in Docker, each Go test with
#                                              HORUS_TEST_DATABASE_URL, then scripts/stack-contract.sh
#   scripts/check.sh journey postgres          only the Postgres part of the journey tier (a CI job)
#   scripts/check.sh journey stack-contract    only the stack contract part (a CI job)
#   scripts/check.sh skips                     prints the count of the tests of cmd/horus that skip
#                                              with the Postgres of the journey tier (the ratchet of
#                                              goals/2026-12-19-check-command/baseline.json)
#
# A tier starts what it needs. Exit code 0 means pass. The last line is
#   CHECK PASS <tier> <n>s
# or
#   CHECK FAIL <tier> <step>: <first failing line>
# A run of one part of the journey tier ends with "CHECK PASS journey <n>s (only: <part>)",
# so no tool reads it as a pass of the tier.
#
# A skipped test prints "SKIP <name>: <reason>". In the journey tier, a skip of a test that
# "allowSkips" of .claude/check.json does not name is a failure.
#
# The fast tier needs go, gofmt and python3. The journey tier also needs docker, and
# scripts/stack-contract.sh names what it needs.
set -u -o pipefail

cd "$(dirname "$0")/.." || exit 1

tier="${1:-}"
part="${2:-}"
start=$(date +%s)
tmp="$(mktemp -d)"
pg_name=""

# The tests of the journey tier that must report "--- PASS". A test that is renamed or removed
# fails the tier, so the list can only change in a pull request that shows it.
must_pass="TestMemoryBroker TestPostgresBroker TestMemoryStore TestPostgresStore
TestWorkerOnPostgres TestWorkerTakesTheLockAgain TestWorkerRunsASpeechJobBesideAnImageJob
TestHorusUI TestRunningStep TestReadinessOnPostgres TestAPIServesMCP TestReadyWithoutTheDatabase
TestAPIServesLAN TestLANLine TestAPIServesFiles TestStackSpeechOnPostgres"

cleanup() {
  if [ -n "$pg_name" ]; then docker rm -f -v "$pg_name" >/dev/null 2>&1; fi
  rm -rf "$tmp"
}
trap cleanup EXIT

seconds() { echo $(( $(date +%s) - start )); }

# fail <step> <line>: the last line of a failed run.
fail() {
  local line
  line="$(printf '%s' "$2" | head -n 1 | sed -e 's/^[[:space:]]*//' | cut -c1-300)"
  echo "CHECK FAIL $tier $1: ${line:-no output}"
  exit 1
}

pass() {
  if [ -n "$part" ]; then
    echo "CHECK PASS $tier $(seconds)s (only: $part)"
  else
    echo "CHECK PASS $tier $(seconds)s"
  fi
  exit 0
}

# need <step> <program>: fail with the name of a missing program.
need() {
  command -v "$2" >/dev/null 2>&1 || fail "$1" "the program $2 is not on the PATH"
}

# first_failure <log>: the first line of a log that tells what failed.
first_failure() {
  local line
  local pattern
  line=""
  for pattern in '^[[:space:]]*--- FAIL' '^(FAIL|panic:)' '^(error|Error|ERROR)' '(^|[^[:alpha:]])(error|Error|ERROR|FAIL|cannot|Cannot)([^[:alpha:]]|$)'; do
    line="$(grep -m 1 -E -- "$pattern" "$1")"
    [ -z "$line" ] || break
  done
  [ -n "$line" ] || line="$(grep -v '^[[:space:]]*$' "$1" | tail -n 1)"
  printf '%s' "$line"
}

# step <name> <command...>: run one step, show its output, and end the run when it fails.
step() {
  local name="$1"
  shift
  echo "== $tier: $name"
  if ! "$@" >"$tmp/$name.log" 2>&1; then
    cat "$tmp/$name.log"
    fail "$name" "$(first_failure "$tmp/$name.log")"
  fi
  cat "$tmp/$name.log"
}

gofmt_clean() {
  local out
  out="$(gofmt -l .)" || return 1
  if [ -n "$out" ]; then
    echo "gofmt -l . prints:"
    echo "$out"
    return 1
  fi
}

vet() {
  go vet ./... && go vet -tags goal ./goals/...
}

# skip_lines <log>: one line "SKIP <name>: <reason>" for each skipped test of a go test -v log.
skip_lines() {
  awk '
    /^[[:space:]]+[^[:space:]]+\.go:[0-9]+: / { reason = $0; sub(/^[[:space:]]+[^[:space:]]+\.go:[0-9]+: /, "", reason) }
    /^=== RUN / { reason = "" }
    /^[[:space:]]*--- SKIP: / {
      name = $0; sub(/^[[:space:]]*--- SKIP: /, "", name); sub(/ \(.*$/, "", name)
      print "SKIP " name ": " (reason == "" ? "no reason given" : reason)
    }' "$1"
}

# go_tests <step> <packages...>: go test -v into a log. It prints the result line of each
# package and one SKIP line for each skipped test. The whole log comes only after a failure.
go_tests() {
  local name="$1"
  shift
  echo "== $tier: $name"
  if ! go test -count=1 -v "$@" >"$tmp/$name.log" 2>&1; then
    cat "$tmp/$name.log"
    fail "$name" "$(first_failure "$tmp/$name.log")"
  fi
  grep -E '^(ok|FAIL|\?)[[:space:]]' "$tmp/$name.log"
  skip_lines "$tmp/$name.log"
}

# allow_skips: the names of "allowSkips" of .claude/check.json, one for each line.
allow_skips() {
  python3 -c 'import json; print("\n".join(json.load(open(".claude/check.json")).get("allowSkips", [])))'
}

# start_postgres: a new Postgres 18.6 container on a free port of 127.0.0.1, with a new
# password that is only in the environment. It sets HORUS_TEST_DATABASE_URL.
start_postgres() {
  local out pw port i
  echo "== $tier: postgres"
  need postgres docker
  if ! out="$(docker info 2>&1)"; then
    fail postgres "$(printf '%s\n' "$out" | grep -m 1 -i -E 'cannot|error|denied' || printf '%s\n' "$out" | tail -n 1)"
  fi
  pw="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
  pg_name="horus-check-pg-$$-$RANDOM"
  if ! out="$(POSTGRES_PASSWORD="$pw" docker run -d --name "$pg_name" -e POSTGRES_PASSWORD -p 127.0.0.1::5432 postgres:18.6 2>&1)"; then
    fail postgres "$(printf '%s\n' "$out" | grep -m 1 -i -E 'error|cannot|denied' || printf '%s\n' "$out" | tail -n 1)"
  fi
  for i in $(seq 1 60); do
    if docker exec "$pg_name" pg_isready -q -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
    [ "$i" -lt 60 ] || fail postgres "the container $pg_name was not ready in 60 s"
    sleep 1
  done
  port="$(docker port "$pg_name" 5432/tcp | head -n 1 | sed 's/.*://')"
  [ -n "$port" ] || fail postgres "the container $pg_name has no port"
  export HORUS_TEST_DATABASE_URL="postgres://postgres:$pw@127.0.0.1:$port/postgres?sslmode=disable"
  echo "postgres:18.6 runs in the container $pg_name on 127.0.0.1:$port"
}

# journey_postgres: each Go test with the database. No test skips in silence.
journey_postgres() {
  local allowed bad missing t line
  need postgres go
  need postgres python3
  start_postgres
  go_tests test ./...
  echo "== $tier: skips"
  allowed="$(allow_skips)" || fail skips ".claude/check.json is not a JSON file with allowSkips"
  bad="$(skip_lines "$tmp/test.log" | while IFS= read -r line; do
    t="${line#SKIP }"; t="${t%%:*}"; t="${t%%/*}"
    printf '%s\n' "$allowed" | grep -q -x -F -- "$t" || echo "$line"
  done)"
  [ -z "$bad" ] || fail skips "$(printf '%s\n' "$bad" | head -n 1) (allowSkips of .claude/check.json does not name it)"
  echo "no test skipped outside allowSkips"
  echo "== $tier: must-pass"
  missing=""
  for t in $must_pass; do
    if grep -E -- "^--- PASS: $t " "$tmp/test.log"; then :; else missing="$missing $t"; fi
  done
  [ -z "$missing" ] || fail must-pass "no line --- PASS for:$missing"
  docker rm -f -v "$pg_name" >/dev/null 2>&1
  pg_name=""
}

case "$tier" in
fast)
  [ -z "$part" ] || { echo "usage: scripts/check.sh fast"; exit 2; }
  need lint-public python3
  need gofmt gofmt
  need vet go
  step lint-public python3 scripts/lint-public.py
  step gofmt gofmt_clean
  step vet vet
  go_tests test ./...
  pass
  ;;
journey)
  case "$part" in
  "") journey_postgres; step stack-contract bash scripts/stack-contract.sh ;;
  postgres) journey_postgres ;;
  stack-contract) step stack-contract bash scripts/stack-contract.sh ;;
  *) echo "usage: scripts/check.sh journey [postgres|stack-contract]"; exit 2 ;;
  esac
  pass
  ;;
skips)
  # The ratchet command. Its last line is the number.
  need postgres go
  start_postgres
  go test -count=1 -v ./cmd/horus >"$tmp/skips.log" 2>&1
  grep -c -- '--- SKIP' "$tmp/skips.log"
  exit 0
  ;;
*)
  echo "usage: scripts/check.sh fast | journey [postgres|stack-contract] | skips"
  exit 2
  ;;
esac
