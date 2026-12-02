#!/bin/sh
# List the open issues that wait for a decision of the account of gh.
#
#   list-waiting.sh [--no-tree] [<owner>/<repo>]
#
# Without the repository, the script takes the repository of the current
# directory. The script reads GitHub once and does not wait. It selects the
# open issues that hold one of the four labels
#
#   cumin/status/awaiting-plan-review     kind plan-review
#   cumin/status/awaiting-merge-decision  kind merge-decision
#   cumin/status/awaiting-acceptance      kind acceptance
#   cumin/status/awaiting-decision        kind decision
#
# and whose assignee is the account of gh. For each waiting issue, it prints
# the kind, the number, the title, the address, and the time of the newest
# "labeled" event of its status label.
#
# Then it prints a tree for each requirement issue: the waiting issue itself
# when it has no parent, else its parent. The tree holds each sub-issue with
# its state and its status label, and each open pull request that closes the
# sub-issue. --no-tree prints the waiting issues only, and reads no parent,
# no sub-issue, and no pull request.
#
# Exit code:
#   0    a good read: the output lists the waiting issues, or one line says
#        that no issue waits
#   2    a wrong argument, a failed read, or an empty read; nothing is listed
#   124  the time limit ended; nothing is listed
#   143  a TERM from another process stopped the script; nothing is listed
#
# Every call of gh is a read: "gh repo view", "gh api" without a method, and
# "gh api graphql" with a query and no mutation.
#
# The script needs gh and standard tools (sh, awk, cat, grep, mktemp, rm,
# sleep).
# The time limit is 120 seconds. CUMIN_LIST_TIME_LIMIT changes it (seconds).

set -u

TAB=$(printf '\t')
# The page sizes of the tree. More is an error, so that the tree never shows
# a part of the sub-issues, of the pull requests, or of the labels as all
# of them.
SUB_ISSUES=100
PULL_REQUESTS=10
LABELS=50

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 2
}

usage="usage: list-waiting.sh [--no-tree] [<owner>/<repo>]"
tree=1
repo=
for arg in "$@"; do
	case $arg in
	--no-tree) tree=0 ;;
	-*) fail "$usage" ;;
	*)
		[ -z "$repo" ] || fail "$usage"
		repo=$arg
		;;
	esac
done
limit=${CUMIN_LIST_TIME_LIMIT:-120}
printf '%s\n' "$limit" | grep -Eq '^[1-9][0-9]*$' || fail "CUMIN_LIST_TIME_LIMIT must be a number of seconds, got '$limit'"

work=$(mktemp -d) || fail "mktemp failed"
child=
watchdog=
cleanup() {
	[ -n "$watchdog" ] && kill "$watchdog" 2>/dev/null
	rm -rf "$work"
}
trap cleanup EXIT
on_limit() {
	[ -n "$child" ] && kill "$child" 2>/dev/null
	echo "error: the time limit of $limit seconds ended before the reads did; nothing is listed" >&2
	exit 124
}
# The watchdog sends USR1, so that a TERM from another process does not look
# like the end of the time limit.
trap on_limit USR1
# A shell does not always run the EXIT trap after a signal, so a signal stops
# gh and the watchdog here.
on_signal() {
	[ -n "$child" ] && kill "$child" 2>/dev/null
	cleanup
	trap - EXIT
	exit "$1"
}
trap 'on_signal 129' HUP
trap 'on_signal 130' INT
trap 'on_signal 143' TERM

# The watchdog ends the script at the time limit. Its output is closed, so
# that a caller that reads the output of the script does not wait for it.
(
	trap 'kill "$sleeper" 2>/dev/null; exit 0' TERM
	sleep "$limit" &
	sleeper=$!
	wait "$sleeper" && kill -USR1 $$
) >/dev/null 2>&1 &
watchdog=$!

# read_gh <name> <gh arguments> writes the output of one gh call to
# $work/<name> and returns the exit code of gh. gh runs in the background,
# because a shell runs a trap only after a foreground command ends.
read_gh() {
	out=$1
	shift
	gh "$@" >"$work/$out" 2>"$work/$out.err" &
	child=$!
	wait "$child"
	status=$?
	child=
	return "$status"
}

# read_list <file> <what> <gh arguments> reads a list. The jq filter of the
# caller prints the line "page" for each page, before the rows of the page.
# An answer without that line is an empty read, not an empty list. A row
# always holds a tab, so no row is the line "page".
read_list() {
	file=$1
	what=$2
	shift 2
	read_gh "$file.raw" "$@" || fail "gh could not read $what: $(cat "$work/$file.raw.err")"
	grep -qx page "$work/$file.raw" || fail "gh returned nothing for $what"
	grep -vx page "$work/$file.raw" >"$work/$file"
	return 0
}

# 1. The repository and the account of gh.
if [ -z "$repo" ]; then
	read_gh repo repo view --json nameWithOwner --jq .nameWithOwner ||
		fail "gh could not read the repository of the current directory: $(cat "$work/repo.err")"
	repo=$(cat "$work/repo")
fi
printf '%s\n' "$repo" | grep -Eq '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$' || fail "the repository must be <owner>/<repo>, got '$repo'"
# The shell has no local variables, so these two names are used nowhere else.
repo_owner=${repo%%/*}
repo_name=${repo#*/}
read_gh login api user --jq .login || fail "gh could not read the account of gh: $(cat "$work/login.err")"
login=$(cat "$work/login")
printf '%s\n' "$login" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9-]*(\[bot\])?$' || fail "gh returned no login for the account of gh"

# 2. The open issues of the account. The list of GitHub holds pull requests
# too; the filter drops them. A row: number, state, assignees, labels,
# address, title. The script checks the state and the assignee again.
read_list issues "the open issues of $login" api --paginate "repos/$repo/issues?state=open&assignee=$login&per_page=100" \
	--jq '"page", (.[] | select(.pull_request == null) | [(.number | tostring), .state, ([.assignees[].login] | join(",")), ([.labels[].name] | join(",")), .html_url, (.title | gsub("[\t\n\r]"; " "))] | join("\t"))'

awk -F '\t' -v login="$login" '
BEGIN {
	kind["cumin/status/awaiting-plan-review"] = "plan-review"
	kind["cumin/status/awaiting-merge-decision"] = "merge-decision"
	kind["cumin/status/awaiting-acceptance"] = "acceptance"
	kind["cumin/status/awaiting-decision"] = "decision"
}
$2 != "open" { next }
{
	assigned = 0
	n = split($3, people, ",")
	for (i = 1; i <= n; i++) if (people[i] == login) assigned = 1
	if (!assigned) next
	n = split($4, labels, ",")
	for (i = 1; i <= n; i++) if (labels[i] in kind) {
		print $1 "\t" kind[labels[i]] "\t" labels[i] "\t" $5 "\t" $6
		next
	}
}' "$work/issues" >"$work/waiting" || fail "awk could not select the waiting issues"

if [ ! -s "$work/waiting" ]; then
	echo "No issue of $repo waits for a decision of $login."
	exit 0
fi

# 3. The time of the newest "labeled" event of the status label of each
# waiting issue. GitHub does not state the order of the events, so the
# script compares the times. The times are ISO 8601 in UTC, so the order of
# the strings is the order of the times.
while IFS=$TAB read -r number kind label url title; do
	read_list "events-$number" "the events of issue $number" api --paginate "repos/$repo/issues/$number/events?per_page=100" \
		--jq '"page", (.[] | select(.event == "labeled") | [.label.name, .created_at] | join("\t"))'
	since=$(awk -F '\t' -v label="$label" '$1 == label && $2 > at { at = $2 } END { print at }' "$work/events-$number")
	printf '%s\t%s\t%s\t%s\t%s\n' "$number" "$kind" "${since:-unknown}" "$url" "$title" >>"$work/listed"
done <"$work/waiting"

# 4. The tree. The parent of each waiting issue, then each requirement issue
# once, with its sub-issues and the open pull requests that close them.
# Official, GraphQL schema: Issue.parent, Issue.subIssues, and
# Issue.closedByPullRequestsReferences, as cumin reads them
# (internal/platform/github/snapshotquery.go).
parentQuery='query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { issue(number: $number) { parent { number repository { nameWithOwner } } } } }'
treeQuery="query(\$owner: String!, \$name: String!, \$number: Int!) { repository(owner: \$owner, name: \$name) { issue(number: \$number) { number state url title labels(first: $LABELS) { pageInfo { hasNextPage } nodes { name } } subIssues(first: $SUB_ISSUES) { pageInfo { hasNextPage } nodes { number state url title labels(first: $LABELS) { pageInfo { hasNextPage } nodes { name } } closedByPullRequestsReferences(first: $PULL_REQUESTS) { pageInfo { hasNextPage } nodes { number state url title } } } } } } }"
if [ "$tree" -eq 1 ]; then
	: >"$work/requirements"
	while IFS=$TAB read -r number kind label url title; do
		read_list "parent-$number" "the parent of issue $number" api graphql -f query="$parentQuery" -f owner="$repo_owner" -f name="$repo_name" -F number="$number" \
			--jq '"page", (.data.repository.issue.parent // empty | "parent\t" + (.number | tostring) + "\t" + .repository.nameWithOwner)'
		# GitHub allows a parent in another repository. The tree query reads
		# one repository, so such a parent is an error, not another issue
		# with the same number.
		other=$(awk -F '\t' -v repo="$repo" '$1 == "parent" && tolower($3) != tolower(repo) { print $3 }' "$work/parent-$number")
		[ -z "$other" ] || fail "the parent of issue $number is in another repository ($other); the script reads one repository"
		requirement=$(awk -F '\t' '$1 == "parent" { print $2 }' "$work/parent-$number")
		requirement=${requirement:-$number}
		grep -qx "$requirement" "$work/requirements" || echo "$requirement" >>"$work/requirements"
	done <"$work/waiting"
	# A row: the kind of the row, then the fields. "issue" and "sub":
	# number, state, labels, address, title. "pull": the number of the
	# sub-issue, number, state, address, title. "more": a list over its
	# page size.
	while read -r requirement; do
		read_list "tree-$requirement" "the sub-issues of issue $requirement" api graphql -f query="$treeQuery" -f owner="$repo_owner" -f name="$repo_name" -F number="$requirement" \
			--jq '"page", (.data.repository.issue | select(. != null) | (["issue", (.number | tostring), .state, ([.labels.nodes[].name] | join(",")), .url, (.title | gsub("[\t\n\r]"; " "))] | join("\t")), (.number as $n | if .labels.pageInfo.hasNextPage then "more\tlabels of issue \($n)" else empty end), (if .subIssues.pageInfo.hasNextPage then "more\tsub-issues" else empty end), (.subIssues.nodes[] | (["sub", (.number | tostring), .state, ([.labels.nodes[].name] | join(",")), .url, (.title | gsub("[\t\n\r]"; " "))] | join("\t")), (.number as $sub | if .labels.pageInfo.hasNextPage then "more\tlabels of issue \($sub)" else empty end), (.number as $sub | if .closedByPullRequestsReferences.pageInfo.hasNextPage then "more\tpull requests of issue \($sub)" else empty end), (.number as $sub | .closedByPullRequestsReferences.nodes[] | ["pull", ($sub | tostring), (.number | tostring), .state, .url, (.title | gsub("[\t\n\r]"; " "))] | join("\t"))))'
		grep -q "^issue$TAB$requirement$TAB" "$work/tree-$requirement" || fail "gh returned no issue $requirement"
		more=$(awk -F '\t' '$1 == "more" { print $2; exit }' "$work/tree-$requirement")
		[ -z "$more" ] || fail "the tree of issue $requirement has more $more than the script reads"
	done <"$work/requirements"
fi

# Every read is done. The rest prints, so the watchdog stops.
trap '' USR1
kill "$watchdog" 2>/dev/null
watchdog=

count=$(grep -c . "$work/listed")
echo "Issues of $repo that wait for a decision of $login: $count"
while IFS=$TAB read -r number kind since url title; do
	printf '%s\n' "- $kind #$number $title" "  $url" "  waiting since $since"
done <"$work/listed"
[ "$tree" -eq 1 ] || exit 0

while read -r requirement; do
	echo
	awk -F '\t' -v waiting="$work/listed" '
	function status(labels,    n, i, part) {
		n = split(labels, part, ",")
		for (i = 1; i <= n; i++) if (index(part[i], "cumin/status/") == 1) return part[i]
		return "no status label"
	}
	function mark(number) { return (number in wait) ? " <- waits: " wait[number] : "" }
	BEGIN { while ((getline line < waiting) > 0) { split(line, w, "\t"); wait[w[1]] = w[2] } }
	$1 == "issue" { print "#" $2 " " $6 " (" tolower($3) ", " status($4) ")" mark($2); print "  " $5 }
	$1 == "sub" { print "  - #" $2 " " $6 " (" tolower($3) ", " status($4) ")" mark($2) }
	$1 == "pull" && $4 == "OPEN" { print "    pull request #" $3 " " $6 " " $5 }
	' "$work/tree-$requirement" || fail "awk could not print the tree of issue $requirement"
	grep -q "^sub$TAB" "$work/tree-$requirement" || echo "  - no sub-issue"
done <"$work/requirements"
exit 0
