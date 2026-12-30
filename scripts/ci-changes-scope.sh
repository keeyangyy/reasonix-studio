#!/usr/bin/env bash
# Read NUL-separated changed paths on stdin (as `git diff -z --name-only
# --no-renames` prints them) and print code/desktop/sdk/scripts scope lines
# for the CI `changes` job.
#
# Docs-like paths (docs/, release-notes/, .agents/, Markdown prose in
# desktop/ and sdk/) skip the source lanes; unknown paths fail closed.
# Embedded content (go:embed), example skill inputs and test fixtures are NOT
# docs: only the doc directories above and ordinary Markdown prose are excluded.
set -euo pipefail

code=true; desktop=true; sdk=true; scripts=true
count=0

is_doc_path() {
  case "$1" in
    *.md|*.mdx|*.txt|*.rst|*.adoc|*.svg|*.png|*.jpg|*.jpeg|*.gif|*.webp|*.ico|*.pdf|*.json|*.jsonl|*.yml|*.yaml|*.toml|*.csv|*.tsv|*.xml|*.html|*.css|*.woff|*.woff2|*.ttf|*.otf|*.eot|*.mp4|*.webm|docs/.nojekyll) return 0 ;;
    *) return 1 ;;
  esac
}

while IFS= read -r -d '' f; do
  count=$((count + 1))
  if [ "$count" -eq 1 ]; then code=false; desktop=false; sdk=false; scripts=false; fi
  case "$f" in
    */*) ;;
    *.md|*.mdx|*.txt) continue ;;
  esac
  case "$f" in
    release-notes/studio/*)
      scripts=true
      if ! is_doc_path "$f"; then code=true; desktop=true; fi ;;
    .agents/*|docs/*|release-notes/*)
      if ! is_doc_path "$f"; then code=true; desktop=true; fi ;;
    benchmarks/*)
      code=true ;;
    desktop/*)
      case "$f" in *.md|*.mdx) : ;; *) desktop=true ;; esac ;;
    sdk/*)
      case "$f" in *.md|*.mdx) : ;; *) code=true; desktop=true; sdk=true ;; esac ;;
    internal/ext/extension/*)
      case "$f" in *.md|*.mdx) : ;; *) code=true; desktop=true; sdk=true ;; esac ;;
    scripts/*|.github/workflows/build-release-windows.yml)
      scripts=true; code=true; desktop=true ;;
    npm/*)
      scripts=true; code=true ;;
    *)
      code=true; desktop=true ;;
  esac
done

printf 'code=%s\ndesktop=%s\nsdk=%s\nscripts=%s\n' "$code" "$desktop" "$sdk" "$scripts"
