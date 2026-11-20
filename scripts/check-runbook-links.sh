#!/usr/bin/env bash
# Verifies that every alert in the rules file has a runbook_url whose #fragment
# matches a heading in the runbook document, using GitHub's slug rules
# (lowercase, punctuation removed, spaces become hyphens). "Each alert links to
# its runbook section" is then enforced by CI instead of by review.
#
# Usage: scripts/check-runbook-links.sh
#   RULES=ops/alerts/inlet.rules.yml DOC=docs/IMPLEMENTATION.md (defaults)

set -euo pipefail

RULES="${RULES:-ops/alerts/inlet.rules.yml}"
DOC="${DOC:-docs/IMPLEMENTATION.md}"

[ -f "$RULES" ] || {
  echo "missing rules file: $RULES"
  exit 2
}
[ -f "$DOC" ] || {
  echo "missing runbook doc: $DOC"
  exit 2
}

slugs=$(grep -E '^#{1,6} ' "$DOC" | sed -E 's/^#+ +//' | tr 'A-Z' 'a-z' | sed -E 's/[^a-z0-9 -]//g; s/ /-/g' || true)

fail=0

alerts=$(grep -cE '^ *- alert:' "$RULES" || true)
urls=$(grep -c 'runbook_url:' "$RULES" || true)
if [ "$alerts" -ne "$urls" ]; then
  echo "FAIL: $alerts alerts but $urls runbook_url annotations"
  fail=1
fi

while IFS= read -r frag; do
  [ -n "$frag" ] || continue
  if printf '%s\n' "$slugs" | grep -qxF -- "$frag"; then
    echo "ok:   #$frag"
  else
    echo "FAIL: no heading in $DOC produces the anchor #$frag"
    fail=1
  fi
done < <(grep 'runbook_url:' "$RULES" | grep -oE '#[A-Za-z0-9_-]+' | tr -d '#')

[ "$fail" -eq 0 ] && echo "all $alerts alerts link to a runbook heading"
exit "$fail"
