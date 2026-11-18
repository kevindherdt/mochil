#!/usr/bin/env bash
# Builds the public repository from this development tree.
#
# It copies a curated list of files into a fresh directory, leaves the git history behind, and
# refuses to finish if it finds anything that looks like a credential or a home-network address.
# The dev tree is never modified.
#
#   ./scripts/export-public.sh /mnt/data/DEV/mochil          # build the export
#   ./scripts/export-public.sh --git /mnt/data/DEV/mochil    # build it and make the first commit
#
# The output directory is deliberately outside this repository: two git repositories in one tree
# is how people end up committing the wrong thing.
set -euo pipefail

src=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
do_git=0
if [[ ${1:-} == --git ]]; then do_git=1; shift; fi
dest=${1:-}
if [[ -z $dest ]]; then
  echo "usage: $(basename "$0") [--git] <destination>" >&2
  exit 2
fi

# Everything the public repo needs. Anything not named here does not ship, which is the point:
# a deny-by-default list cannot leak a file someone added later.
dirs=(
  .github cmd internal
  android/app/src android/gradle android/gradle.properties android/gradlew android/gradlew.bat
  android/build.gradle.kts android/settings.gradle.kts android/lint.xml android/gradle.properties
  config contracts deployment example nix scripts screenshots
)
root_files=(
  .gitignore .dockerignore .env.example CHANGELOG.md VERSION CONTRIBUTING.md Containerfile Containerfile.calibre Containerfile.narration
  DESIGN.md LICENSE PRODUCT.md README.md SECURITY.md THIRD_PARTY_NOTICES.md TRADEMARK.md
  compose.calibre.yaml compose.narration.yaml compose.yaml
  go.mod go.sum package.json package-lock.json mochil.example.json
)

excludes=(
  --exclude='.DS_Store' --exclude='*.pyc' --exclude='__pycache__/'
  --exclude='build/' --exclude='.gradle/' --exclude='.kotlin/'
  --exclude='local.properties' --exclude='keystore.properties' --exclude='.signing/'
  --exclude='*.apk' --exclude='*.aab' --exclude='*.jks' --exclude='*.keystore'
  --exclude='*.bak*' --exclude='*.orig' --exclude='*.rej'
  --exclude='dist/' --exclude='HERMES_PLAN.md' --exclude='PERFORMANCE.md'
)

if [[ -e $dest ]]; then
  echo "refusing to write into an existing path: $dest" >&2
  echo "move it aside first, or choose another destination" >&2
  exit 1
fi
mkdir -p "$dest"

copied=0
for d in "${dirs[@]}"; do
  [[ -e $src/$d ]] || continue
  mkdir -p "$dest/$(dirname "$d")"
  rsync -a "${excludes[@]}" "$src/$d" "$dest/$(dirname "$d")/"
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

# Nothing below is allowed to reach a public repository. The scan runs on the copy, so what it
# inspects is exactly what would be published.
echo
echo "scanning the export for secrets and home-network details..."
# Two rules, because they mean different things. Credentials are wrong anywhere. A private-range
# address is a leak in shipped code and documentation, but it is exactly right inside a test that
# asserts private ranges are refused — so those files are exempt from the address rule only.
creds=$(cd "$dest" && grep -rIlE \
  'oc_sk_[A-Za-z0-9_-]{8,}|sk-[A-Za-z0-9]{16,}|ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{12,}|-----BEGIN [A-Z ]*PRIVATE KEY|x-opencode-session' \
  --exclude='export-public.sh' . 2>/dev/null || true)

addresses=$(cd "$dest" && grep -rIlE \
  '192\.168\.[0-9]+\.[0-9]+|\b10\.[0-9]+\.[0-9]+\.[0-9]+\b|\b172\.(1[6-9]|2[0-9]|3[01])\.[0-9]+\.[0-9]+\b' \
  --exclude='export-public.sh' --exclude='*_test.go' --exclude='*Test.kt' --exclude='*.test.mjs' \
  --exclude-dir=test . 2>/dev/null || true)

hits=$(printf '%s\n%s\n' "$creds" "$addresses" | sed '/^$/d' | sort -u)

problems=0
if [[ -n $hits ]]; then
  echo "found credential or home-network patterns in:" >&2
  printf '  %s\n' $hits >&2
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
echo "clean: no credentials, environment files, signing material or LAN addresses."

files=$(cd "$dest" && find . -type f | wc -l | tr -d ' ')
bytes=$(du -sh "$dest" | cut -f1)
echo
echo "export: $files files, $bytes"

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
