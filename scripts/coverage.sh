#!/usr/bin/env bash
# Produce Go set profiles for Codecov and check statement coverage locally.
set -euo pipefail

case "${1:-}" in
    core)
        minimum=80
        go test -covermode=set -coverprofile=core.out ./core/...
        ;;
    root)
        minimum=85
        raw=$(mktemp)
        trap 'rm -f "$raw"' EXIT
        go test -covermode=set -coverpkg=./... -coverprofile="$raw" ./...
        # Each test binary reports the same instrumented blocks. Keep a block
        # once, marked covered if any binary hit it, just as go tool cover does.
        awk '
            NR == 1 { print; next }
            !($1 in size) { order[++n] = $1; size[$1] = $2 }
            $3 > 0 { hit[$1] = 1 }
            END {
                for (i = 1; i <= n; i++) {
                    block = order[i]
                    print block, size[block], hit[block] + 0
                }
            }
        ' "$raw" > root.out
        ;;
    *) echo "usage: coverage.sh core|root" >&2; exit 2 ;;
esac

# Compare the unrounded statement counts, independently of Codecov's line metric.
awk -v scope="$1" -v minimum="$minimum" '
    NR > 1 { total += $2; if ($3 > 0) covered += $2 }
    END {
        if (!total) exit 1
        printf "%s coverage: %.2f%% (%d/%d statements, minimum %d%%)\n", scope, 100 * covered / total, covered, total, minimum
        exit (100 * covered < minimum * total)
    }
' "$1.out"
