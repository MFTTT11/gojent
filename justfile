# Non-root modules. Keep in sync with the go.work use directives.
modules := "codjent examples/google mcp providers/anthropic providers/google providers/openai stores/postgres stores/sqlite telemetry"

# Create the local Go workspace (go.work is not tracked)
workspace:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ ! -f go.work ]; then
        go work init
    fi
    go work use . {{modules}}

# Run unit tests for the root module and every other module
test:
    #!/usr/bin/env bash
    set -euo pipefail
    go test -race ./...
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" test
    done

# Measure core statement coverage and enforce the 80% minimum
core-coverage:
    #!/usr/bin/env bash
    set -euo pipefail
    profile=$(mktemp)
    trap 'rm -f "$profile"' EXIT
    go test -coverprofile="$profile" ./core/...
    # Weight blocks by statement count and check before rounding.
    awk '
        NR > 1 { total += $2; if ($3 > 0) covered += $2 }
        END {
            if (!total) exit 1
            percent = 100 * covered / total
            printf "Core coverage: %.2f%% (%d/%d statements, minimum 80%%)\n", percent, covered, total
            if (ENVIRON["GITHUB_OUTPUT"])
                printf "coverage=%.2f%%\n", percent >> ENVIRON["GITHUB_OUTPUT"]
            exit (percent < 80)
        }
    ' "$profile"

# Run go vet for the root module and every other module
vet:
    #!/usr/bin/env bash
    set -euo pipefail
    go vet ./...
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" vet
    done

# Build the root module and every other module
build:
    #!/usr/bin/env bash
    set -euo pipefail
    go build ./...
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" build
    done

# Run static analysis for the root module and every other module
lint:
    #!/usr/bin/env bash
    set -euo pipefail
    golangci-lint run ./...
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" lint
    done

# Check module and package dependency boundaries
arch-check:
    go run ./scripts/archcheck

# Compile all Go code snippets in docs/ and README.md
doc-check:
    go run ./scripts/doccheck

# Tidy go.mod and go.sum in every module
tidy:
    #!/usr/bin/env bash
    set -euo pipefail
    go mod tidy
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" tidy
    done

# Check that every module's go.mod and go.sum are tidy
tidy-check:
    #!/usr/bin/env bash
    set -euo pipefail
    go mod tidy -diff
    for dir in {{modules}}; do
        echo "== $dir =="
        just --justfile "$dir/justfile" tidy-check
    done

# Format all Go source files according to standard Go formatting
fmt:
    gofmt -s -w .

# Check that all Go source files are formatted according to standard Go formatting
fmt-check:
    #!/usr/bin/env bash
    set -e
    unformatted=$(gofmt -l .)
    if [ -n "$unformatted" ]; then
        echo "[ERROR] The following files are not formatted:"
        echo "$unformatted"
        echo ""
        echo "Please run 'just fmt' or 'gofmt -s -w .' to format your code before committing."
        exit 1
    fi
    echo "Formatting check passed."

# Validate per-module changelogs and pending release metadata
release-check:
    go run ./scripts/releaseplan

# Test repository shell scripts
scripts-test:
    bash scripts/release-notes-test.sh

# Run all checks (formatting, tidy, vet, build, lint, architecture, release metadata, tests, and scripts)
check: fmt-check tidy-check vet build lint arch-check release-check test core-coverage scripts-test
