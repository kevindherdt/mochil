#!/usr/bin/env bash
# Refuse a credential in the tree, in the index, or in history.
#
# This exists because one did get in: HINDSIGHT_LLM_KEY sat in hindsight/.env for
# 61 commits in November 2026 before anyone noticed, and the first scan missed it
# by grepping for the generic sk- shape when the provider issues oc_sk_. A pattern
# that cannot match the key it is looking for reports "clean" and is worse than no
# check at all — and a pattern that is too broad screams at ordinary identifiers.
# Both failure modes were hit while writing this file; the list below is the
# prefix set that actually works, and it is the same one scripts/export-public.sh
# scans with, so the two cannot drift apart.
#
# Usage: scripts/check-secrets.sh [--history]
#   (no args)   scan the working tree and the index — cheap enough for a pre-commit hook
#   --history   also walk every commit; slow, for CI and before a release
set -euo pipefail

# Literal credential prefixes plus private-key headers. `sk_` is deliberately
# absent: it matches ordinary identifiers (isbn_ask matches sk_[A-Za-z0-9]{16,}
# once the regex is unanchored), so including it reports a finding on this
# repository's own source.
PATTERN='oc_sk_[A-Za-z0-9_-]{8,}'
PATTERN+='|sk-[A-Za-z0-9]{16,}'
PATTERN+='|ghp_[A-Za-z0-9]{20,}'
PATTERN+='|gho_[A-Za-z0-9]{20,}'
PATTERN+='|github_pat_[A-Za-z0-9_]{20,}'
PATTERN+='|AKIA[0-9A-Z]{12,}'
PATTERN+='|xox[baprs]-[A-Za-z0-9-]{10,}'
PATTERN+='|-----BEGIN [A-Z ]*PRIVATE KEY'

# Files allowed to contain the pattern, because describing the pattern is their job.
allow_re='(^|/)(check-secrets\.sh|export-public\.sh)$'

# Generated trees. graphify-out/ alone is ~190 MB of JSON describing our own
# identifiers, takes minutes to grep, and holds nothing a human wrote.
skip_args=(--exclude-dir=.git --exclude-dir=node_modules --exclude-dir=build
           --exclude-dir=dist --exclude-dir=.gradle --exclude-dir=.kotlin
           --exclude-dir=graphify-out --exclude-dir=.impeccable
           --exclude-dir=artifacts)

status=0
report() { echo "credential candidate in $1 — $2" >&2; status=1; }

# The working tree, including files never added to git. `git grep` only sees
# tracked and staged content, which is precisely how the one real leak survived:
# it sat in a file nobody had staged. A plain recursive grep is the check that
# catches a new .env before it is ever committed.
matches=$(grep -rInE "$PATTERN" "${skip_args[@]}" . 2>/dev/null | grep -vE "$allow_re" | head -20 || true)
if [[ -n "$matches" ]]; then
    printf '%s\n' "$matches" >&2
    report "the working tree" "see matches above"
fi

matches=$(git grep -nIE "$PATTERN" --cached -- . ":(exclude)scripts/check-secrets.sh" 2>/dev/null \
          | grep -vE "$allow_re" | head -20 || true)
if [[ -n "$matches" ]]; then
    printf '%s\n' "$matches" >&2
    report "the git index" "see matches above"
fi

if [[ "${1:-}" == "--history" ]]; then
    # Deleted files are the point: the one that bit us was removed long before
    # anyone looked. Scanned over the patch stream rather than per-commit so a
    # 1,277-commit repository stays a single pass.
    matches=$(git log --all -p 2>/dev/null | grep -E "$PATTERN" | grep -vE "$allow_re" | head -20 || true)
    if [[ -n "$matches" ]]; then
        printf '%s\n' "$matches" >&2
        report "commit history" "a credential is reachable in history"
    fi
fi

if (( status != 0 )); then
    echo >&2
    echo "A credential must not be committed. Rotate it, remove it from history with" >&2
    echo "git filter-repo --path <file> --invert-paths, and keep the value in the" >&2
    echo "environment or an untracked file (see .gitignore: **/.env)." >&2
    exit 1
fi

echo "secrets: clean"
