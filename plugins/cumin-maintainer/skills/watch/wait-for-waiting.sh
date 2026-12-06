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
#   2    a wrong argument, or a seen file that the script cannot read
#   3    at least one new entry is printed, and the seen file cannot be
#        written: the message says so, and the next call reports the same
#        entries again
#   4    no entry is new, and the seen file cannot be written: the message
#        says that the seen file is out of date, so an entry that left the
#        list and waits again may not show as new, or, when no seen file
#        exists, that the watch cannot tell which entries are new
#   124  the time limit ended with no new entry: the message holds "time
#        limit", the number and the reason of the failed reads, and "nothing
#        is known" when no read was good
#
# The seen file holds the entries that wait and that the script reported,
# one line each. After each good read, the script writes the entries of that
# read there, so an entry that left the list and comes back is new again.
# The script writes the file also when the entries are the same, so a seen
# file that cannot be written always shows, with the exit code 3 or 4. A
# read that fails is skipped: list-waiting.sh ends with another exit code
# than 0, or its output is not a list. Such a read never counts as "nothing
# waits", and it keeps the seen file.
#
# The default seen file is
# ${XDG_STATE_HOME:-~/.local/state}/cumin-maintainer/watch-seen/<owner>/<repository>,
# for the repository that the first good read names. The script creates it
# and its directories. A name of GitHub holds no "/", so two repositories
# never share a seen file. The script passes the path to awk in the
# environment, because awk -v changes a backslash.
#
# The script reads GitHub only through list-waiting.sh, which only reads. It
# reads no file of the account that runs cumin. It needs gh for
# list-waiting.sh and standard tools: sh, awk, cat, cp, date, dirname,
# grep, head, mkdir, mktemp, mv, rm, sleep.
#
# Defaults: --timeout 28800 (8 hours), --interval 60. The first read has
# the whole time limit of one read (CUMIN_LIST_TIME_LIMIT of list-waiting.sh,
# 120 seconds). A later read has at most the time that is left, and no read
# starts when less than one interval is left. A read that only this cut ends
# is no failed read: GitHub did not fail.

set -u

TAB=$(printf '\t')
list=$(dirname "$0")/../session-start/list-waiting.sh
list_limit=${CUMIN_LIST_TIME_LIMIT:-120}

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 2
}

usage="usage: wait-for-waiting.sh [--seen <path>] [--timeout <seconds>] [--interval <seconds>]"
seen=
timeout=28800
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
for pair in "--timeout=$timeout" "--interval=$interval" "CUMIN_LIST_TIME_LIMIT=$list_limit"; do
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
# tmp is the new seen file while the script writes it.
tmp=
cleanup() {
	[ -z "$child" ] || kill "$child" 2>/dev/null
	[ -z "$tmp" ] || rm -f "$tmp" 2>/dev/null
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
# fails, with the reason in $work/reason, when the read is not good. It
# returns 3 when only the time limit of this script ended the read.
read_github() {
	limit=$list_limit
	if [ "$reads" -gt 1 ]; then
		left=$((deadline - $(date +%s)))
		[ "$left" -ge 1 ] || left=1
		[ "$left" -ge "$limit" ] || limit=$left
	fi
	CUMIN_LIST_TIME_LIMIT=$limit
	export CUMIN_LIST_TIME_LIMIT
	run_child "$list" --no-tree >"$work/out" 2>"$work/err"
	code=$?
	[ "$code" -ne 124 ] || [ "$limit" -ge "$list_limit" ] || return 3
	if [ "$code" -ne 0 ]; then
		message=$(head -n 1 "$work/err")
		printf '%s\n' "list-waiting.sh ended with $code: ${message#error: }" >"$work/reason"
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
good_reads=0
failed_reads=0
last_failed=
because=
while :; do
	reads=$((reads + 1))
	read_github
	result=$?
	if [ "$result" -eq 3 ]; then
		# Only the time limit of this script ended the read.
		reads=$((reads - 1))
		break
	elif [ "$result" -eq 0 ]; then
		good_reads=$((good_reads + 1))
		IFS=$TAB read -r _ repo <"$work/read"
		if [ -z "$seen" ]; then
			state=${XDG_STATE_HOME:-}
			if [ -z "$state" ]; then
				[ -n "${HOME:-}" ] || fail "neither XDG_STATE_HOME nor HOME is set, so the script has no place for the seen file"
				state=$HOME/.local/state
			fi
			seen=$state/cumin-maintainer/watch-seen/${repo%%/*}/${repo#*/}
			# A directory that cannot be created is a seen file that
			# cannot be written: the write below fails, and its message
			# names the directory.
			if mkdir -p "${seen%/*}" 2>/dev/null; then
				check_seen
			else
				because=" because the directory '${seen%/*}' cannot be created"
			fi
		fi
		awk 'NR > 1' "$work/read" >"$work/entries"
		awk -F "$TAB" '{ print $1 FS $2 FS $3 }' "$work/entries" >"$work/keys"
		SEEN=$seen awk -F "$TAB" '
			BEGIN { while ((getline line < ENVIRON["SEEN"]) > 0) reported[line] = 1 }
			!(($1 FS $2 FS $3) in reported)
		' "$work/entries" >"$work/new"
		[ ! -s "$work/new" ] || cat "$work/new"
		# The new file replaces the old one in one step, so a stop of the
		# script leaves one of the two.
		tmp=$seen.tmp.$$
		cp "$work/keys" "$tmp" 2>/dev/null && mv "$tmp" "$seen" 2>/dev/null || {
			message="the seen file '$seen' cannot be written$because"
			if [ -s "$work/new" ]; then
				printf 'error: %s\n' "$message, so the next call reports the same entries again" >&2
				exit 3
			fi
			if [ -e "$seen" ]; then
				printf 'error: %s\n' "$message, so it is out of date: an entry that left the list and waits again may not show as new" >&2
			else
				printf 'error: %s\n' "$message, so the watch cannot tell which entries are new" >&2
			fi
			exit 4
		}
		tmp=
		[ ! -s "$work/new" ] || exit 0
	else
		failed_reads=$((failed_reads + 1))
		last_failed=$(head -n 1 "$work/reason")
		[ -n "$last_failed" ] || last_failed="list-waiting.sh gave no reason"
	fi
	now=$(date +%s)
	[ "$now" -lt "$deadline" ] || break
	left=$((deadline - now))
	if [ "$left" -le "$interval" ]; then
		# The next read would start at the time limit and end at once.
		run_child sleep "$left"
		break
	fi
	run_child sleep "$interval"
done

message="the time limit of $timeout seconds ended with no new entry."
[ "$failed_reads" -eq 0 ] || message="$message Reads of GitHub that failed: $failed_reads of $reads (the last failure: $last_failed)."
# The first read has the whole time limit of one read, so a call with no
# good read had at least one failed read.
[ "$good_reads" -gt 0 ] || message="$message So nothing is known about the issues that wait."
printf '%s\n' "$message" >&2
exit 124
