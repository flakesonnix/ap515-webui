#!/usr/bin/env bash
# Tag a release and push the tag.
# GitHub release built by .github/workflows/release.yml on tag push:
# the workflow injects the version via -ldflags, so a mismatch in the
# default Version variable only affects local/default builds.
set -euo pipefail

usage() {
    echo "Usage: $0 vX.Y.Z [--dry-run] [--strict]" >&2
    echo "  --dry-run  print git tag/push commands without running them (skips clean-tree check)" >&2
    echo "  --strict   fail if internal/server/server.go Version != tag version (default: warn only)" >&2
}

tag=""
dry_run=0
strict=0

for arg in "$@"; do
    case "$arg" in
        --dry-run)
            dry_run=1
            ;;
        --strict)
            strict=1
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        -*)
            echo "error: unknown option: $arg" >&2
            usage
            exit 2
            ;;
        *)
            if [[ -n "$tag" ]]; then
                echo "error: unexpected extra argument: $arg" >&2
                usage
                exit 2
            fi
            tag="$arg"
            ;;
    esac
done

if [[ -z "$tag" || ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    usage
    exit 2
fi

version="${tag#v}"

# Operate from the repo root regardless of where the script is invoked from,
# unless the caller already runs it from a tree containing the sources.
script_dir="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
if [[ ! -f "internal/server/server.go" && -f "$script_dir/../internal/server/server.go" ]]; then
    cd "$script_dir/.."
fi

# Warn (or fail with --strict) if the default Version disagrees with the tag.
# Release builds override it via -ldflags in .github/workflows/release.yml.
version_line="$(grep 'var Version' internal/server/server.go || true)"
current_version="$(printf '%s\n' "$version_line" | sed -nE 's/.*var Version[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' | head -n 1)"
if [[ "$current_version" != "$version" ]]; then
    echo "warning: internal/server/server.go Version is '${current_version:-<unset>}' but tag is '$tag' ($version); release builds override Version via -ldflags in release.yml, but update 'var Version' for release builds to match" >&2
    if [[ "$strict" -eq 1 ]]; then
        echo "error: Version mismatch (fatal with --strict)" >&2
        exit 1
    fi
fi

# Require a changelog section for this version before tagging.
if ! grep -F "## [$version]" CHANGELOG.md >/dev/null 2>&1; then
    echo "error: CHANGELOG.md has no '## [$version]' section; add changelog section first" >&2
    exit 1
fi

# Refuse to tag a dirty tree (skipped for --dry-run, which changes nothing).
if [[ "$dry_run" -eq 0 ]]; then
    if [[ -n "$(git status --porcelain)" ]]; then
        echo "error: working tree is not clean; commit or stash changes first:" >&2
        git status --short >&2
        exit 1
    fi
fi

if [[ "$dry_run" -eq 1 ]]; then
    echo "git tag -a $tag -m \"release $tag\""
    echo "git push origin $tag"
else
    echo "git tag -a $tag -m \"release $tag\""
    git tag -a "$tag" -m "release $tag"
    echo "git push origin $tag"
    git push origin "$tag"
fi
