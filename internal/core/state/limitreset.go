package state

// This file is the limit reset file of the Host (CWK-LIMIT-013): `cumin
// quota reset add` and `cumin quota reset remove` write it. The Operator
// runs one of them at a time, so the file has one writer at a time and
// needs no lock (docs/ja/designs/usage-limits/index.md).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// LimitResetFileName is the name of the limit reset file in the state
// directory.
const LimitResetFileName = "quota-reset.json"

// limitResetVersion is the version of the limit reset file. It is separate
// from Version, the version of the state file.
const limitResetVersion = 1

// LimitReset is the registration of a limit reset: a right of the plan of
// Claude that the Operator may use until it expires.
type LimitReset struct {
	// ExpiresAt is the expiry of the registered limit reset. Zero is no
	// registration.
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	// RemovedAt is the time of the last removal. Zero is no removal yet.
	RemovedAt time.Time `json:"removed_at,omitzero"`
}

type limitResetFile struct {
	Version int `json:"version"`
	LimitReset
}

// ReadLimitReset reads the limit reset file. A missing file is no
// registration and no error. A file that cannot be read, or of another
// shape or version, is an error that names the path.
func ReadLimitReset(path string) (LimitReset, error) {
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return LimitReset{}, nil
	case err != nil:
		return LimitReset{}, fmt.Errorf("limit reset: read %s: %w", path, err)
	}
	var read limitResetFile
	if err := json.Unmarshal(raw, &read); err != nil {
		return LimitReset{}, fmt.Errorf("limit reset: read %s: %w", path, err)
	}
	if read.Version != limitResetVersion {
		return LimitReset{}, fmt.Errorf("limit reset: read %s: version %d, want %d", path, read.Version, limitResetVersion)
	}
	return read.LimitReset, nil
}

// WriteLimitReset writes the limit reset file through a temporary file and
// a rename, so that a reader never reads half a file.
func WriteLimitReset(path string, r LimitReset) error {
	raw, err := json.MarshalIndent(limitResetFile{Version: limitResetVersion, LimitReset: r}, "", "  ")
	if err != nil {
		return fmt.Errorf("limit reset: write %s: %w", path, err)
	}
	return writeFile(path, append(raw, '\n'))
}
