#!/usr/bin/env bash
# Builds the public repository from this development tree.
#
# It copies a curated list of files into a fresh directory, leaves the git history behind, and
# refuses to finish if it finds anything that looks like a credential or a home-network address.
# The dev tree is never modified.
#
#   ./scripts/export-public.sh ~/mochil                       # build the export
#   ./scripts/export-public.sh --git ~/mochil                 # build it and make the first commit
#
# The output directory is deliberately outside this repository: two git repositories in one tree
# is how people end up committing the wrong thing.
set -euo pipefail

src=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
do_git=0
do_gates=0
while [[ ${1:-} == --* ]]; do
  case $1 in
    --git) do_git=1 ;;
    --gates) do_gates=1 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done
dest=${1:-}
if [[ -z $dest ]]; then
  echo "usage: $(basename "$0") [--git] [--gates] <destination>" >&2
  exit 2
fi

# Everything the public repo needs. Anything not named here does not ship, which is the point:
# a deny-by-default list cannot leak a file someone added later.
# Note: docs/ is deliberately not shipped wholesale. It holds the internal engineering record —
# roadmaps, plans, the codex, and dated per-release notes; the three files below are the ones a
# reader needs. Dated audits live in the archive, not here.
dirs=(
  .github cmd internal web design
  android/app android/gradle android/gradle.properties android/gradlew android/gradlew.bat
  android/build.gradle.kts android/settings.gradle.kts android/lint.xml
  .githooks config contracts deployment example nix scripts screenshots
)
root_files=(
  .gitignore .dockerignore .graphifyignore .env.example CHANGELOG.md VERSION CONTRIBUTING.md Containerfile Containerfile.calibre Containerfile.narration
  DESIGN.md LICENSE README.md SECURITY.md THIRD_PARTY_NOTICES.md TRADEMARK.md
  compose.calibre.yaml compose.narration.yaml compose.yaml
  go.mod go.sum package.json package-lock.json mochil.example.json flake.nix android/README.md
  docs/ARCHITECTURE_ROADMAP.md docs/NARRATION.md docs/design-tokens.md
)

# Two kinds of entry here, and only one is bookkeeping. Signing material and build output are
# excluded defensively: `git ls-files` never lists them, so these only matter if someone force-adds
# a keystore, which is exactly when they matter. The rest are for files that are genuinely tracked,
# and those must name something real — HERMES_PLAN.md and PERFORMANCE.md were excluded here for
# months while also being listed as private, so neither mechanism was the one keeping them out, and
# an exclusion that matches nothing is indistinguishable from one that works.
excludes=(
  --exclude='.DS_Store' --exclude='*.pyc' --exclude='__pycache__/'
  --exclude='build/' --exclude='.gradle/' --exclude='.kotlin/'
  --exclude='local.properties' --exclude='keystore.properties' --exclude='.signing/'
  --exclude='*.apk' --exclude='*.aab' --exclude='*.jks' --exclude='*.keystore'
  --exclude='*.bak*' --exclude='*.orig' --exclude='*.rej'
  --exclude='dist/' --exclude='node_modules/'
)

if [[ -e $dest ]]; then
  echo "refusing to write into an existing path: $dest" >&2
  echo "move it aside first, or choose another destination" >&2
  exit 1
fi
mkdir -p "$dest"

copied=0
# Copy only what git tracks, never the working tree. rsyncing a directory ships whatever happens
# to be sitting in it locally — a built `internal/web/static/next/`, a `web/test-results/`, a
# stray `.env` — none of which is gitignored by accident. Listing the tracked files makes the
# export a projection of the commit, which is the only thing you can review before publishing.
# A missing entry here would otherwise be skipped in silence and its files would simply not ship,
# so it is collected and reported rather than `continue`d past.
gone=()
for d in "${dirs[@]}"; do
  [[ -e $src/$d ]] || { gone+=("$d"); continue; }
  git -C "$src" ls-files -z -- "$d" \
    | rsync -a --files-from=- --from0 "${excludes[@]}" "$src/" "$dest/"
  copied=$((copied + 1))
done
for f in "${root_files[@]}"; do
  [[ -f $src/$f ]] || continue
  mkdir -p "$dest/$(dirname "$f")"
  cp -p "$src/$f" "$dest/$f"
  copied=$((copied + 1))
done

# config/ ships as an empty folder: the server writes its own config on first run, and the dev
# copy here holds live provider keys.
rm -rf "$dest/config"
mkdir -p "$dest/config"
: > "$dest/config/.gitkeep"

echo "copied $copied paths into $dest"

if (( ${#gone[@]} )); then
  echo "STOP: these entries in dirs/ name nothing in this tree:" >&2
  printf '  %s\n' "${gone[@]}" >&2
  echo "Their files would have been dropped without a word. Remove them, or fix the path if it moved." >&2
  exit 1
fi

# The allowlist above is deny-by-default, which is what keeps a secret out — but it silently drops
# files added later, and that produced three separate CI failures (a gate script's .dockerignore,
# the android app module's build files, and docs the README links to). So the allowlist has to
# agree with the tree: every tracked file either ships or is named as private here.
# Every entry must name something that exists. A dead exclusion is how a real one gets added
# later without anyone noticing it does nothing.
private_paths=(
  'artifacts/'
  'android/.signing/' 'android/local.properties' 'android/.maestro/'
  'config/' 'docs/' 'tools/'
  'AGENTS.md'
)
missing=()
while IFS= read -r f; do
  skip=0
  for p in "${private_paths[@]}"; do [[ $f == "$p"* ]] && { skip=1; break; }; done
  (( skip )) && continue
  [[ -e $dest/$f ]] || missing+=("$f")
done < <(git -C "$src" ls-files)
if (( ${#missing[@]} )); then
  echo "STOP: these tracked files are neither shipped nor listed as private:" >&2
  printf '  %s\n' "${missing[@]}" >&2
  echo "add them to dirs/root_files, or to private_paths if they must not ship. Nothing was committed." >&2
  exit 1
fi
echo "complete: every tracked file ships, except the ones listed as private"

# The reverse direction of the check above. `missing` catches a tracked file that ships by nobody's
# decision; this catches a private_paths entry that protects nothing, which reads as a safeguard
# while being dead text. Both were found stale on this tree twice, so it is checked rather than
# trusted.
# Tested against the working tree, not the index: several entries guard files that must never be
# tracked in the first place (`artifacts/`, `.signing/`, `local.properties`) and an index-only
# check would demand their removal.
dead=()
for p in "${private_paths[@]}"; do
  found=0
  while IFS= read -r f; do [[ $f == "$p"* ]] && { found=1; break; }; done < <(git -C "$src" ls-files)
  if (( ! found )) && [[ -e $src/$p ]]; then found=1; fi
  (( found )) || dead+=("$p")
done
if (( ${#dead[@]} )); then
  echo "STOP: these private_paths entries match no tracked file:" >&2
  printf '  %s\n' "${dead[@]}" >&2
  echo "drop them, or fix the path if it moved. Nothing was committed." >&2
  exit 1
fi

# Nothing below is allowed to reach a public repository. The scan runs on the copy, so what it
# inspects is exactly what would be published.
echo
echo "scanning the export for secrets and home-network details..."
# Two rules, because they mean different things. Credentials are wrong anywhere. A private-range
# address is a leak in shipped code and documentation, but it can be exactly right inside a test
# that asserts private ranges are accepted or refused — so a test file is scanned rather than
# exempted, and only the specific call that needs an address is allowed. A whole-file exemption for
# `*_test.go`/`*Test.kt`/`test/` is how a real LAN address shipped through four exports inside the
# Lua suite: the exemption named the file, not the assertion.
# Two ranges, described rather than quoted, so this script stays clean under its own rule.
addr_re='192\.168\.[0-9]+\.[0-9]+|\b10\.[0-9]+\.[0-9]+\.[0-9]+\b|\b172\.(1[6-9]|2[0-9]|3[01])\.[0-9]+\.[0-9]+\b'
# Addresses that are examples by convention: the 10.0.0.x and 192.168.1.x a tutorial uses, the
# 172.20.x Docker hands out, the 10.0.2.2 the Android emulator uses to reach its host, and the
# link-local metadata endpoint a test checks is refused. These say "a private address" to any
# reader; they do not say where anyone's network is. Anything else in a private range is flagged
# wherever it appears, test file or not — that distinction is what this rule is for, and a line
# allowlist would only grow until it hid something again.
example_re='192\.168\.1\.[0-9]+|\b10\.0\.0\.[0-9]+\b|\b172\.20\.[0-9]+\.[0-9]+\b|169\.254\.169\.254|\b10\.0\.2\.[0-9]+\b'
creds=$(cd "$dest" && grep -rIlE \
  'oc_sk_[A-Za-z0-9_-]{8,}|sk-[A-Za-z0-9]{16,}|ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{12,}|-----BEGIN [A-Z ]*PRIVATE KEY|x-opencode-session' \
  --exclude='export-public.sh' . 2>/dev/null || true)

addresses=$(cd "$dest" && {
  # Any file containing a private-range address, with the conventional example addresses masked out
  # of the matched lines first, so a line that only says 10.0.0.1 drops away and a line naming a
  # real subnet survives. The mask is per line and the address is restored for the report, so the
  # finding still names what was found.
  grep -rInE "$addr_re" \
    --exclude='export-public.sh' --exclude-dir=node_modules --exclude-dir=.git . 2>/dev/null \
    | sed -E "s/($example_re)/EXAMPLEADDR/g" \
    | grep -E "$addr_re" \
    | cut -d: -f1 || true
} | sed '/^$/d' | sort -u || true)

hits=$(printf '%s\n%s\n' "$creds" "$addresses" | sed '/^$/d' | sort -u)

problems=0
if [[ -n $hits ]]; then
  echo "found credential or home-network patterns in:" >&2
  printf '  %s\n' $hits >&2
  problems=1
fi

# A fourth class, and the one this repository kept leaking: absolute paths belonging to whoever
# developed it. The tree's own disk path is not a secret, but a public copy of the software should
# never tell a reader where one machine keeps its disks, and a script whose only working default is
# one box's layout is broken for everyone else. Four shipped files carried such a path when this
# rule was added — a build script's temp dir, a test fixture's error message, an install doc's
# volume, and a release script's output directory.
# `$HOME`-relative and `/srv`, `/opt`, `/usr`-style paths are left alone: those are portable, and
# they are what the fixes replaced the private ones with. So is `/mnt/<anything-else>/`: an e-reader
# or a NAS mounts storage at names like `/mnt/books/`, and a plugin test naming that is describing
# its platform, not one person's disk. What is flagged is the tree's own disk root and
# `/home/<name>/`.
#
# This script has to name the pattern it searches for, so the one line carrying it is skipped — and
# only that line: the `path_re` assignment below. The check after the scan re-reads this file and
# refuses unless the pattern appears exactly once, there. While an earlier version carried a *list*
# of exempt files instead, the two files on it still shipped private paths: the list hid exactly
# what it claimed to have fixed.
path_re='(/mnt/data/|/home/[a-z][a-z0-9_-]*/)'
localpaths=$(cd "$dest" && grep -rInE "$path_re" \
  --exclude='export-public.sh' \
  --exclude-dir=.git . 2>/dev/null \
  | cut -d: -f1 | sort -u || true)
if [[ -n $localpaths ]]; then
  echo "found absolute paths belonging to a developer's machine in:" >&2
  printf '  %s\n' $localpaths >&2
  problems=1
fi
# The exemption above is exactly one line, and it stays exactly one: this file must contain the
# pattern once, on the assignment that defines it (`path_re=…`). Anything else here that matches,
# including a marked comment quoting a real path, fails the export. Bounded this way because an
# exemption nobody watches grows back — and a marker anyone can copy is not a bound.
selfhits=$(grep -nE "$path_re" "$dest/scripts/export-public.sh" 2>/dev/null || true)
selfcount=$(printf '%s\n' "$selfhits" | grep -c . || true)
selfok=$(printf '%s\n' "$selfhits" | grep -cE '^[0-9]+:path_re=' || true)
if [[ $selfcount != 1 || $selfok != 1 ]]; then
  echo "the export script must name the private-path pattern exactly once, on its path_re assignment:" >&2
  printf '%s\n' "$selfhits" | sed 's/^/  scripts\/export-public.sh:/' >&2
  problems=1
fi

envfiles=$(cd "$dest" && find . -type f \( -name '.env' -o -name '*.env' -o -name '.env.*' \) ! -name '*.example' -print)
if [[ -n $envfiles ]]; then
  echo "found environment files that are not templates:" >&2
  printf '  %s\n' $envfiles >&2
  problems=1
fi

binaries=$(cd "$dest" && find . -type f \( -name '*.apk' -o -name '*.aab' -o -name '*.jks' -o -name '*.keystore' -o -name '*.pyc' \) -print)
if [[ -n $binaries ]]; then
  echo "found build output or signing material:" >&2
  printf '  %s\n' $binaries >&2
  problems=1
fi

if (( problems )); then
  echo
  echo "STOP: the export is not clean. Fix the findings above (or add an exclude) and run again." >&2
  echo "Nothing was committed. The copy is at $dest for inspection." >&2
  exit 1
fi
echo "clean: no credentials, environment files, signing material, LAN addresses or developer paths."

files=$(cd "$dest" && find . -type f | wc -l | tr -d ' ')
bytes=$(du -sh "$dest" | cut -f1)
echo
echo "export: $files files, $bytes"

if (( do_gates )); then
  echo
  echo "running the export's own gates (this is what CI will do)..."
  ( cd "$dest" && npm ci --silent >/dev/null 2>&1 && npm run test:frontend >/tmp/gates-frontend.log 2>&1 ) \
    || { echo "STOP: frontend tests failed in the export:" >&2; tail -20 /tmp/gates-frontend.log >&2; exit 1; }
  ( cd "$dest" && ./scripts/check-store-readiness.sh ) \
    || { echo "STOP: check-store-readiness.sh failed in the export" >&2; exit 1; }
  ( cd "$dest" && ./scripts/check-module-sizes.sh ) \
    || { echo "STOP: check-module-sizes.sh failed in the export" >&2; exit 1; }
  echo "gates passed in the export"
  rm -rf "$dest/node_modules"
fi

if (( do_git )); then
  cd "$dest"
  git init -q -b main
  git add -A
  git -c user.name="Kevin De Herdt" -c user.email="kevin@kdhmedia.net" \
    commit -q -m "Mochil: a self-hosted library for books, comics, audio and video"
  echo "first commit: $(git log --oneline -1)"
  echo "add the remote when you are ready: git remote add origin git@github.com:kevindherdt/mochil.git"
else
  echo "inspect it, then re-run with --git to create the repository."
fi
