#!/bin/sh
# The dependency rule of docs/architecture.md. Exits non-zero on a violation.
# Run by `task arch`.
#
#   1. internal/core depends on no adapter, not on the overlay, not on the
#      engine, not on Ebitengine and not on cgo. Outside the standard library
#      it may use only itself, internal/ports and internal/pixel.
#   2. core/entity and core/valobj import only the standard library (so not
#      internal/ports, and not each other).
#   3. internal/pixel uses only the standard library and core/valobj, no cgo.
#   4. Nothing under internal/ imports an adapter; only cmd/ and tools/ may.
#
# It lives in a script, not in Taskfile.yml, because Task reads `{{...}}` as
# its own template and `go list -f` needs those braces.
#
# Every go command runs with GOOS=darwin: the owner's Go env file pins
# GOOS=linux, which would also switch cgo off. See CLAUDE.md.
set -eu

export GOOS=darwin

MOD=github.com/nxdir-s/msct
fail=0

bad() {
	echo "arch: $1"
	fail=1
}

# deps lists every package a pattern depends on, nonstd the ones outside the
# standard library, and pick filters such a list with grep.
deps() { go list -deps "$@"; }
nonstd() { go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' "$@"; }
pick() {
	list="$1"
	shift
	printf '%s\n' "$list" | grep "$@" || true
}

core="$(deps ./internal/core/...)"
for p in internal/adapters internal/overlay internal/engine ebiten; do
	hits="$(pick "$core" -F -e "$p")"
	[ -z "$hits" ] || bad "internal/core depends on $p: $(echo $hits)"
done
hits="$(pick "$core" -x -e C -e runtime/cgo)"
[ -z "$hits" ] || bad "internal/core uses cgo: $(echo $hits)"

own="$(nonstd ./internal/core/...)"
hits="$(pick "$own" -v -e "^$MOD/internal/core/" -e "^$MOD/internal/ports\$" -e "^$MOD/internal/pixel\$")"
[ -z "$hits" ] || bad "internal/core may use only the standard library, internal/ports and internal/pixel, but depends on: $(echo $hits)"

for p in entity valobj; do
	own="$(nonstd "./internal/core/$p")"
	hits="$(pick "$own" -v -x -e "$MOD/internal/core/$p")"
	[ -z "$hits" ] || bad "core/$p must import only the standard library, but depends on: $(echo $hits)"
done

own="$(nonstd ./internal/pixel)"
hits="$(pick "$own" -v -x -e "$MOD/internal/pixel" -e "$MOD/internal/core/valobj")"
[ -z "$hits" ] || bad "internal/pixel may use only the standard library and core/valobj, but depends on: $(echo $hits)"
pix="$(deps ./internal/pixel)"
hits="$(pick "$pix" -x -e C -e runtime/cgo)"
[ -z "$hits" ] || bad "internal/pixel uses cgo: $(echo $hits)"

imports="$(go list -f '{{$p := .ImportPath}}{{range .Imports}}{{$p}} imports {{.}}{{"\n"}}{{end}}' ./internal/...)"
hits="$(pick "$imports" -F -e " imports $MOD/internal/adapters/")"
[ -z "$hits" ] || bad "only cmd/ and tools/ may import an adapter: $(echo $hits)"

if [ "$fail" -ne 0 ]; then
	exit 1
fi
echo "arch: ok"
