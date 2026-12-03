#!/bin/sh
# Wait until GitHub shows an issue that waits for a decision of the account
# of gh and that this script did not report before.
#
#   wait-for-waiting.sh [--seen <path>] [--timeout <seconds>] [--interval <seconds>]
#
# At the interval, the script runs list-waiting.sh --no-tree of the skill
# session-start, which reads the waiting issues of the repository of the
# current directory from GitHub. When the list holds an entry that the seen
# file does not hold, the script prints each new entry on one line and ends:
#
#   <kind> TAB <repository> TAB <issue> TAB <title> TAB <URL>
#
# An entry is the same when its kind, its repository, and its issue are the
# same. The entries go to the standard output, and every other message goes
# to the standard error.
#
# Exit code:
#   0    at least one new entry is printed
#   2    a wrong argument, or the seen file cannot be written
#   124  the time limit ended with no new entry: the message holds "time
#        limit", and the number and the reason of the failed reads
#
# The seen file holds the entries that wait and that the script reported,
# one line each. After a good read, the script writes the entries of that
# read there, so an entry that left the list and comes back is new again. A
# read that fails is skipped: list-waiting.sh ends with another exit code
# than 0, or its output is not a list. Such a read never counts as "nothing
# waits", and it keeps the seen file.
#
# The default seen file is
# ${XDG_STATE_HOME:-~/.local/state}/cumin-maintainer/watch-seen-<owner>-<repository>,
# for the repository that the first good read names. The script creates it
# and its directory.
#
# The script reads GitHub only through list-waiting.sh, which only reads. It
# reads no file of the account that runs cumin. It needs gh for
# list-waiting.sh and standard tools: sh, awk, cat, cmp, cp, date, head,
# mkdir, mktemp, mv, rm, sleep.
#
# Defaults: --timeout 1500, --interval 60. A read that takes longer than the
# time that is left ends at the time limit (CUMIN_LIST_TIME_LIMIT of
# list-waiting.sh).

set -u

TAB=$(printf '\t')
list=$(dirname "$0")/../session-start/list-waiting.sh
list_limit=${CUMIN_LIST_TIME_LIMIT:-120}

fail() {
	echo "error: $*" >&2
	exit 2
}

usage="usage: wait-for-waiting.sh [--seen <path>] [--timeout <seconds>] [--interval <seconds>]"
seen=
timeout=1500
interval=60
while [ $# -gt 0 ]; do
	case $1 in
	--seen | --timeout | --interval)
		[ $# -ge 2 ] || fail "$1 needs a value. $usage"
		case $1 in
		--seen) seen=$2 ;;
		--timeout) timeout=$2 ;;
		--interval) interval=$2 ;;
		esac
		shift 2
		;;
	*) fail "unknown argument '$1'. $usage" ;;
	esac
done
for pair in "--timeout=$timeout" "--interval=$interval"; do
	printf '%s\n' "${pair#*=}" | grep -Eq '^[1-9][0-9]*$' || fail "${pair%%=*} must be a number of seconds, got '${pair#*=}'"
done

# check_seen fails when the seen file exists and the script cannot read it.
check_seen() {
	if [ -e "$seen" ] && { [ ! -f "$seen" ] || [ ! -r "$seen" ]; }; then
		fail "the seen file '$seen' is not a file that the script can read"
	fi
}
[ -z "$seen" ] || check_seen

work=$(mktemp -d) || fail "mktemp failed"
child=
cleanup() {
	[ -z "$child" ] || kill "$child" 2>/dev/null
	rm -rf "$work"
}
trap cleanup EXIT
# A shell runs a trap only after a foreground command ends, so the reads and
# the sleeps run in the background, and a signal stops them here.
on_signal() {
	cleanup
	trap - EXIT
	exit "$1"
}
trap 'on_signal 129' HUP
trap 'on_signal 130' INT
trap 'on_signal 143' TERM

# run_child runs one command in the background, waits for it, and returns
# its exit code.
run_child() {
	"$@" &
	child=$!
	wait "$child"
	status=$?
	child=
	return "$status"
}

# read_github writes one good read of GitHub to $work/read: the line
# "repository TAB <owner>/<repo>", then one line for each waiting issue. It
# fails, with the reason in $work/reason, when the read is not good.
read_github() {
	limit=$list_limit
	left=$((deadline - $(date +%s)))
	[ "$left" -ge 1 ] || left=1
	if printf '%s\n' "$limit" | grep -Eq '^[1-9][0-9]*$' && [ "$left" -lt "$limit" ]; then
		limit=$left
	fi
	CUMIN_LIST_TIME_LIMIT=$limit
	export CUMIN_LIST_TIME_LIMIT
	run_child "$list" --no-tree >"$work/out" 2>"$work/err"
	code=$?
	if [ "$code" -ne 0 ]; then
		message=$(head -n 1 "$work/err")
		echo "list-waiting.sh ended with $code: ${message#error: }" >"$work/reason"
		return 1
	fi
	# The output of list-waiting.sh: a first line that names the repository
	# and the count, then three lines for each waiting issue.
	awk '
	function bad(why) { print "the output of list-waiting.sh is not a list: " why > "/dev/stderr"; failed = 1; exit 1 }
	NR == 1 {
		if ($0 ~ /^Issues of [^ ]+ that wait for a decision of [^ ]+: [0-9]+$/) { repo = $3; count = $NF + 0 }
		else if ($0 ~ /^No issue of [^ ]+ waits for a decision of [^ ]+\.$/) { repo = $4; count = 0 }
		else bad("the first line names no repository")
		lines[++n] = "repository\t" repo
		next
	}
	/^- [a-z-]+ #[0-9]+ / {
		if (open) bad("an issue has no address")
		kind = $2
		number = substr($3, 2)
		title = substr($0, length("- " kind " #" number " ") + 1)
		open = 1
		next
	}
	/^  waiting since / { next }
	/^  [^ ]/ {
		if (!open) bad("an address belongs to no issue")
		lines[++n] = kind "\t" repo "\t" number "\t" title "\t" substr($0, 3)
		open = 0
		next
	}
	{ bad("line " NR " is unknown") }
	END {
		if (failed) exit 1
		if (NR == 0) bad("the output is empty")
		if (open) bad("an issue has no address")
		if (n - 1 != count) bad("the first line counts " count " issues, but " (n - 1) " are listed")
		for (i = 1; i <= n; i++) print lines[i]
	}' "$work/out" >"$work/read" 2>"$work/reason"
}

start=$(date +%s)
deadline=$((start + timeout))
reads=0
failed_reads=0
last_failed=
while :; do
	reads=$((reads + 1))
	if read_github; then
		IFS=$TAB read -r _ repo <"$work/read"
		if [ -z "$seen" ]; then
			state=${XDG_STATE_HOME:-}
			if [ -z "$state" ]; then
				[ -n "${HOME:-}" ] || fail "neither XDG_STATE_HOME nor HOME is set, so the script has no place for the seen file"
				state=$HOME/.local/state
			fi
			seen=$state/cumin-maintainer/watch-seen-${repo%%/*}-${repo#*/}
			mkdir -p "$state/cumin-maintainer" 2>/dev/null || fail "the directory of the seen file '$seen' cannot be created"
			check_seen
		fi
		awk 'NR > 1' "$work/read" >"$work/entries"
		awk -F "$TAB" '{ print $1 FS $2 FS $3 }' "$work/entries" >"$work/keys"
		awk -F "$TAB" -v seen="$seen" '
			BEGIN { while ((getline line < seen) > 0) reported[line] = 1 }
			!(($1 FS $2 FS $3) in reported)
		' "$work/entries" >"$work/new"
		[ ! -s "$work/new" ] || cat "$work/new"
		if ! cmp -s "$work/keys" "$seen" 2>/dev/null; then
			# The new file replaces the old one in one step, so a stop of
			# the script leaves one of the two.
			cp "$work/keys" "$seen.tmp.$$" 2>/dev/null && mv "$seen.tmp.$$" "$seen" 2>/dev/null || {
				rm -f "$seen.tmp.$$"
				fail "the seen file '$seen' cannot be written, so the next call reports the same entries again"
			}
		fi
		[ ! -s "$work/new" ] || exit 0
	else
		failed_reads=$((failed_reads + 1))
		last_failed=$(head -n 1 "$work/reason")
		[ -n "$last_failed" ] || last_failed="list-waiting.sh gave no reason"
	fi
	now=$(date +%s)
	[ "$now" -lt "$deadline" ] || break
	left=$((deadline - now))
	[ "$left" -lt "$interval" ] || left=$interval
	run_child sleep "$left"
done

message="the time limit of $timeout seconds ended with no new entry."
if [ "$failed_reads" -eq "$reads" ]; then
	message="$message Reads of GitHub that failed: $failed_reads of $reads (the last failure: $last_failed), so nothing is known about the issues that wait."
elif [ "$failed_reads" -gt 0 ]; then
	message="$message Reads of GitHub that failed: $failed_reads of $reads (the last failure: $last_failed)."
fi
echo "$message" >&2
exit 124
