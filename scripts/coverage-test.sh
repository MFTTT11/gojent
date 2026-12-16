#!/usr/bin/env bash
# Exercise both coverage gates with small, deterministic Go profiles.
set -euo pipefail

script="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/coverage.sh"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
cat > go <<'STUB'
#!/usr/bin/env bash
set -eu
for arg in "$@"; do
    case "$arg" in
        -coverprofile=*) cp fixture.out "${arg#-coverprofile=}"; exit 0 ;;
    esac
done
exit 1
STUB
chmod +x go
export PATH="$tmp:$PATH"

# Hit in just one binary, in both, or in neither. Weight by statements.
cat > fixture.out <<'PROFILE'
mode: set
pkg/a.go:1.1,2.1 16 0
pkg/a.go:2.1,3.1 1 1
pkg/a.go:3.1,4.1 3 0
pkg/a.go:1.1,2.1 16 1
pkg/a.go:2.1,3.1 1 1
pkg/a.go:3.1,4.1 3 0
PROFILE
bash "$script" root > result
grep -Fq "17/20 statements" result
diff -u - root.out <<'PROFILE'
mode: set
pkg/a.go:1.1,2.1 16 1
pkg/a.go:2.1,3.1 1 1
pkg/a.go:3.1,4.1 3 0
PROFILE

for scope in root core; do
    minimum=85
    if [[ "$scope" == core ]]; then minimum=80; fi
    # One statement short, even though the displayed value rounds up.
    covered=$((minimum * 1000 - 1))
    printf 'mode: set\npkg/a.go:1.1,2.1 %d 1\npkg/a.go:2.1,3.1 %d 0\n' \
        "$covered" "$((100000 - covered))" > fixture.out
    if bash "$script" "$scope" > result; then
        echo "accepted below-threshold $scope coverage" >&2
        exit 1
    fi
    grep -Fq "$covered/100000 statements" result
done
