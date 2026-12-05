package main

// This file is `cumin quota reset add` and `cumin quota reset remove`
// (CWK-LIMIT-013): the Operator registers a limit reset of the plan of
// Claude with its expiry, and removes the registration after the use. The
// two commands write only the limit reset file
// (docs/ja/designs/usage-limits/index.md).

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/cloveclovedev/cumin-works/internal/core/config"
	"github.com/cloveclovedev/cumin-works/internal/core/state"
)

// hostZone is the time zone of the Host, for an expiry without a zone.
// Tests replace it.
var hostZone = time.Local

// expiryLayout is the form of an expiry in the time zone of the Host.
const expiryLayout = "2006-01-02 15:04"

const quotaResetAddUsage = `usage: cumin quota reset add --expires <time>
  <time> is RFC 3339 ("2026-12-20T09:00:00+09:00"), or "YYYY-MM-DD HH:MM" in the time zone of the Host.`

// limitResetFile is the path of the limit reset file in the state
// directory.
func limitResetFile() (string, error) {
	dir, err := config.DefaultStateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, state.LimitResetFileName), nil
}

// parseExpiry reads an expiry in RFC 3339, or in expiryLayout in the time
// zone of the Host.
func parseExpiry(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation(expiryLayout, s, hostZone); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("the time %q is neither RFC 3339 nor \"YYYY-MM-DD HH:MM\"", s)
}

func runQuotaResetAdd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cumin quota reset add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	expires := fs.String("expires", "", "the expiry of the limit reset")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitBadUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "cumin quota reset add: unexpected argument %q\n%s\n", fs.Arg(0), quotaResetAddUsage)
		return exitBadUsage
	}
	if *expires == "" {
		fmt.Fprintf(stderr, "cumin quota reset add: --expires is missing\n%s\n", quotaResetAddUsage)
		return exitBadUsage
	}
	expiry, err := parseExpiry(*expires)
	if err != nil {
		fmt.Fprintf(stderr, "cumin quota reset add: %v\n%s\n", err, quotaResetAddUsage)
		return exitBadUsage
	}
	if !expiry.After(now()) {
		fmt.Fprintf(stderr, "cumin quota reset add: the expiry %s is not in the future. Nothing was registered.\n",
			expiry.Local().Format(time.DateTime))
		return exitFailure
	}

	path, err := limitResetFile()
	if err != nil {
		fmt.Fprintf(stderr, "cumin quota reset add: %v\n", err)
		return exitFailure
	}
	// A second add replaces the expiry and keeps the time of the last
	// removal.
	reset, err := state.ReadLimitReset(path)
	if err != nil {
		fmt.Fprintf(stderr, "cumin quota reset add: %v\n", err)
		return exitFailure
	}
	reset.ExpiresAt = expiry
	if err := state.WriteLimitReset(path, reset); err != nil {
		fmt.Fprintf(stderr, "cumin quota reset add: %v\n", err)
		return exitFailure
	}
	fmt.Fprintf(stdout, "cumin registered the limit reset until %s. Run \"cumin quota reset remove\" after you use it.\n",
		expiry.Local().Format(time.DateTime))
	return exitOK
}

func runQuotaResetRemove(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cumin quota reset remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitBadUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "cumin quota reset remove: unexpected argument %q\nusage: cumin quota reset remove\n", fs.Arg(0))
		return exitBadUsage
	}

	path, err := limitResetFile()
	if err != nil {
		fmt.Fprintf(stderr, "cumin quota reset remove: %v\n", err)
		return exitFailure
	}
	// The removal keeps nothing of the file: the expiry goes, and the time
	// of the removal replaces the last one. So the command needs no read,
	// and a broken file does not stop it.
	if err := state.WriteLimitReset(path, state.LimitReset{RemovedAt: now()}); err != nil {
		fmt.Fprintf(stderr, "cumin quota reset remove: %v\n", err)
		return exitFailure
	}
	fmt.Fprintln(stdout, "cumin removed the registration of the limit reset.")
	return exitOK
}
