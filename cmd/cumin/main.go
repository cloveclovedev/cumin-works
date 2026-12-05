// Command cumin is the workflow engine of cumin-works.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// Exit codes.
const (
	exitOK       = 0
	exitFailure  = 1
	exitBadUsage = 2
)

// command is one subcommand that the Operator uses. The list comes from
// docs/ja/requirements/cumin-core.md.
type command struct {
	name    string // may have two words, such as "quota allow"
	summary string
	// run gets the arguments after the name.
	run func(args []string, stdout, stderr io.Writer) int
}

var commands = []command{
	{"run", "Run as a resident program. launchd starts this command.", runRun},
	{"status", "Show running agents, issues that wait for a Maintainer, and the quota usage.", runStatus},
	{"quota allow", "Allow cumin to use all of the current 5h quota window.", runQuotaAllow},
	{"quota reset add", "Register a limit reset of the plan with its expiry: \"quota reset add --expires <time>\".", runQuotaResetAdd},
	{"quota reset remove", "Remove the registration of the limit reset after you use it.", runQuotaResetRemove},
	{"stop", "Ask the running cumin to finish its agent runs, start no new work, and exit: \"stop --after-current-runs\".", runStop},
	{"setup", "Set up cumin on the Host: \"setup github-apps\" registers the GitHub App of each role, \"setup launchd\" makes launchd run cumin.", runSetup},
}

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// runCLI runs cumin with the given arguments and returns the exit code.
// Tests call it without starting a process.
func runCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cumin", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // runCLI prints the usage itself
	showVersion := fs.Bool("version", false, "print the version of cumin")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return exitOK
		}
		fmt.Fprintf(stderr, "cumin: %v\n\n", err)
		printUsage(stderr)
		return exitBadUsage
	}

	rest := fs.Args()
	if *showVersion {
		if len(rest) > 0 {
			fmt.Fprintf(stderr, "cumin: --version takes no command\n")
			return exitBadUsage
		}
		fmt.Fprintln(stdout, "cumin "+version())
		return exitOK
	}
	if len(rest) == 0 {
		printUsage(stderr)
		return exitBadUsage
	}

	cmd, ok := findCommand(rest)
	if !ok {
		fmt.Fprintf(stderr, "cumin: unknown command %q\n\n", strings.Join(rest, " "))
		printUsage(stderr)
		return exitBadUsage
	}

	return cmd.run(rest[len(strings.Fields(cmd.name)):], stdout, stderr)
}

// findCommand matches the start of args against the command names.
func findCommand(args []string) (command, bool) {
	for _, c := range commands {
		words := strings.Fields(c.name)
		if len(args) < len(words) {
			continue
		}
		if strings.Join(args[:len(words)], " ") == c.name {
			return c, true
		}
	}
	return command{}, false
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "cumin is the workflow engine of cumin-works.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  cumin <command>")
	fmt.Fprintln(w, "  cumin --version")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	// The summaries start in one column, after the longest name.
	width := 0
	for _, c := range commands {
		width = max(width, len(c.name))
	}
	for _, c := range commands {
		fmt.Fprintf(w, "  %-*s %s\n", width, c.name, c.summary)
	}
}
