#!/usr/bin/env bash
# Reads the paths a pull request changed, one per line, and says what CI may
# leave out (#789). Prints GitHub Actions outputs.
#
#   docs_only  every path is documentation, so nothing is tested or built
#   cfsolver   cfsolver-py/ changed, so its image must be built

set -euo pipefail

docs_only=true
cfsolver=false
any=false
while IFS= read -r path; do
  [[ -n "$path" ]] || continue
  any=true
  case "$path" in
    cfsolver-py/*.md) ;;
    cfsolver-py/*) cfsolver=true docs_only=false ;;
    docs/* | THIRD_PARTY_LICENSES/* | .github/ISSUE_TEMPLATE/* | *.md | LICENSE) ;;
    *) docs_only=false ;;
  esac
done
# An empty list means the changes could not be read: leave nothing out.
[[ "$any" == true ]] || docs_only=false

printf 'docs_only=%s\ncfsolver=%s\n' "$docs_only" "$cfsolver"
