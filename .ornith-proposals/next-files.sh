#!/bin/sh
# Prints the next 2 unreviewed non-test .go files, smallest package first within a stable order.
# Skips heavily-audited areas. Reads .ornith-proposals/REVIEWED.txt (one path per line).
cd /mnt/data/DEV/opds || exit 1
find internal -name '*.go' ! -name '*_test.go' \
  ! -path 'internal/web/koreader*' ! -path 'internal/wiki/*' \
  ! -path 'internal/document/*' ! -path 'internal/obsidianimport/*' \
  | sort | while read -r f; do
      grep -qxF "$f" .ornith-proposals/REVIEWED.txt || echo "$f"
    done | head -2
