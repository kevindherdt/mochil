#!/usr/bin/env bash
# Reap the worktrees a claim creates for cards that were worked in the main tree.
#
# `hermes kanban claim <id>` always materialises the card's declared workspace — on a
# project-scoped board that is `.worktrees/<id>` on branch `mochil/<id>-…`, even when the
# work actually happens in the main checkout. Left alone those accumulate as phantom
# worktrees and branches that make `git worktree list` lie about what is in flight.
#
# Safe by construction: a tree is only removed when it is clean AND its branch is already
# contained in the base branch (nothing is lost). Anything dirty or carrying unmerged
# commits is reported and kept.
#
#   scripts/kanban-reap.sh            # report only
#   scripts/kanban-reap.sh --apply    # remove the safe ones
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
base=${BASE_BRANCH:-main}
apply=false
[[ ${1:-} == --apply ]] && apply=true

kept_dirty=0; kept_unmerged=0; reaped=0

report() { printf '%-4s %s\n' "$1" "$2"; }

for dir in .worktrees/*/; do
    [[ -d $dir ]] || continue
    dir=${dir%/}
    branch=$(git -C "$dir" rev-parse --abbrev-ref HEAD 2>/dev/null || echo '?')
    if [[ -n $(git -C "$dir" status --porcelain 2>/dev/null) ]]; then
        report keep "$dir — uncommitted changes"
        kept_dirty=$((kept_dirty + 1))
        continue
    fi
    ahead=$(git rev-list --count "$base..$branch" 2>/dev/null || echo '?')
    if [[ $ahead != 0 ]]; then
        report keep "$dir — $ahead commit(s) not in $base"
        kept_unmerged=$((kept_unmerged + 1))
        continue
    fi
    if $apply; then
        git worktree remove --force "$dir"
        report reaped "$dir ($branch)"
    else
        report would-reap "$dir ($branch)"
    fi
    reaped=$((reaped + 1))
done

# Branches from old cards whose worktree is already gone.
attached=$(git worktree list --porcelain | awk '/^branch /{sub("refs/heads/", "", $2); print $2}')
while read -r branch; do
    [[ -n $branch ]] || continue
    if grep -qxF "$branch" <<<"$attached"; then continue; fi
    ahead=$(git rev-list --count "$base..$branch" 2>/dev/null || echo '?')
    if [[ $ahead != 0 ]]; then
        report keep "$branch — $ahead commit(s) not in $base"
        kept_unmerged=$((kept_unmerged + 1))
        continue
    fi
    if $apply; then
        git branch -d "$branch" >/dev/null && report reaped "$branch (merged branch)"
    else
        report would-reap "$branch (merged branch)"
    fi
    reaped=$((reaped + 1))
done < <(git branch --list 'mochil/t_*' --format='%(refname:short)')

if $apply; then git worktree prune; fi

printf '\n%s: %d reapable, %d kept unmerged, %d kept dirty\n' \
    "$($apply && echo reaped || echo dry-run)" "$reaped" "$kept_unmerged" "$kept_dirty"
