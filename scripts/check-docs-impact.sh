#!/usr/bin/env bash
set -euo pipefail

body="${DOCS_IMPACT_PR_BODY:-${PR_BODY:-}}"
if [ -n "${DOCS_IMPACT_PR_BODY_FILE:-}" ]; then
	body="$(<"$DOCS_IMPACT_PR_BODY_FILE")"
fi
# Strip CR and HTML comments so template guidance cannot satisfy declarations.
body="$(printf '%s' "$body" | tr -d '\r')"
if command -v perl >/dev/null 2>&1; then
	body="$(printf '%s' "$body" | perl -0777 -pe 's/<!--.*?-->//gs')"
fi

changed_input=""
if [ "$#" -gt 0 ]; then
	changed_input="$(printf '%s\n' "$@")"
elif [ -n "${DOCS_IMPACT_CHANGED_FILES_FILE:-}" ]; then
	changed_input="$(<"$DOCS_IMPACT_CHANGED_FILES_FILE")"
elif [ -n "${DOCS_IMPACT_CHANGED_FILES:-}" ]; then
	changed_input="$DOCS_IMPACT_CHANGED_FILES"
else
	base="${DOCS_IMPACT_BASE_SHA:-${BASE_SHA:-}}"
	head="${DOCS_IMPACT_HEAD_SHA:-${HEAD_SHA:-HEAD}}"
	if [ -z "$base" ]; then
		base="$(git merge-base origin/main "$head" 2>/dev/null || git merge-base main "$head")"
	fi
	diff_base="$base"
	if merge_base="$(git merge-base "$base" "$head" 2>/dev/null)"; then
		diff_base="$merge_base"
	fi
	changed_input="$(git diff --name-only --no-renames "$diff_base" "$head")"
fi

user_visible=()
docs_changed=()
while IFS= read -r file; do
	[ -z "$file" ] && continue
	case "$file" in
		docs/*.md|README.md|README.*.md|*/README.md|*/README.*.md) docs_changed+=("$file") ;;
	esac
	case "$file" in
		*_test.go|*.test.*|*.spec.*|*/__tests__/*|*/go.mod|*/go.sum|go.mod|go.sum|*/pnpm-lock.yaml|*/package-lock.json)
			continue
			;;
	esac
	case "$file" in
		cmd/reasonix/*|\
		cmd/reasonix-studio-host/*|\
		cmd/studio-delta/*|\
		desktop/*|\
		internal/*|\
		integrations/*|\
		npm/*|\
		sdk/*|\
		.goreleaser.yaml|\
		scripts/desktop-build.sh)
			user_visible+=("$file")
			;;
	esac
done <<< "$changed_input"

if [ "${#user_visible[@]}" -eq 0 ]; then
	echo "No user-visible product files changed; documentation impact check skipped."
	exit 0
fi

line="$(printf '%s\n' "$body" | grep -Eim1 '^[[:space:]>#*_-]*Documentation-impact[[:space:]]*:' || true)"
value="${line#*:}"
value="${value#"${value%%[![:space:]]*}"}"
value="${value%"${value##*[![:space:]]}"}"
lower="$(printf '%s' "$value" | tr '[:upper:]' '[:lower:]')"

# Automated dependency PRs have no hand-written body, so the required field can
# never be present. The bump itself is the change and the release notes cover
# it, so exempt the bot instead of parking a permanent red check on every
# dependabot PR.
case "${PR_AUTHOR:-${GITHUB_ACTOR:-}}" in
dependabot\[bot\]|dependabot|app/dependabot)
	echo "Documentation impact check skipped: automated dependency PR"
	exit 0
	;;
esac

fail() {
	echo "Documentation impact check failed: $1" >&2
	echo "User-visible files:" >&2
	printf '  - %s\n' "${user_visible[@]}" >&2
	if [ "${#docs_changed[@]}" -gt 0 ]; then
		echo "Embedded documentation files:" >&2
		printf '  - %s\n' "${docs_changed[@]}" >&2
	fi
	echo "Required PR field:" >&2
	echo "  Documentation-impact: updated - <what changed>" >&2
	echo "  Documentation-impact: none - <why existing docs remain correct>" >&2
	exit 1
}

[ -n "$line" ] || fail "missing Documentation-impact field"
if [ "${#docs_changed[@]}" -gt 0 ]; then
	[[ "$lower" =~ ^updated[[:space:]]*[-:][[:space:]]*[^[:space:]].*$ ]] || fail "documentation files changed, so Documentation-impact must explain what was updated"
else
	[[ "$lower" =~ ^none[[:space:]]*[-:][[:space:]]*[^[:space:]].*$ ]] || fail "no documentation file changed, so Documentation-impact must explain why none is required"
fi

echo "Documentation impact check passed: $value"
