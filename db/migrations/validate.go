package migrations

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"time"
)

const timestampLayout = "20060102150405"

var migrationFileRE = regexp.MustCompile(`^(\d{14})_([0-9a-z_-]+)\.(up|down)\.sql$`)

// Validate checks the embedded SQL migration files for naming conflicts.
// bun (uptrace/bun v1.2.15) identifies a migration only by the numeric
// timestamp prefix of its filename (see extractMigrationName) and treats the
// text after the underscore as a comment, so two files sharing the same
// prefix are merged into one migration where the last registered file
// silently overwrites the other. Malformed names are also silently skipped by
// Discover, whose error is only printed in this package's init. Validate
// fails on: invalid file names, invalid timestamps, duplicate timestamp
// prefixes, and up/down files without their counterpart.
func Validate() error {
	return validateFS(sqlMigrations)
}

func validateFS(fsys fs.FS) error {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return err
	}

	type pair struct{ up, down string }

	var errs []string
	byTimestamp := map[string]map[string]*pair{}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		matches := migrationFileRE.FindStringSubmatch(name)
		if matches == nil {
			errs = append(errs, fmt.Sprintf(
				"%s: invalid name, want <14-digit timestamp>_<name>.(up|down).sql", name))
			continue
		}

		timestamp, comment, direction := matches[1], matches[2], matches[3]
		if _, err := time.Parse(timestampLayout, timestamp); err != nil {
			errs = append(errs, fmt.Sprintf(
				"%s: timestamp prefix is not a valid YYYYMMDDHHMMSS value", name))
			continue
		}

		comments := byTimestamp[timestamp]
		if comments == nil {
			comments = map[string]*pair{}
			byTimestamp[timestamp] = comments
		}
		files := comments[comment]
		if files == nil {
			files = &pair{}
			comments[comment] = files
		}
		if direction == "up" {
			files.up = name
		} else {
			files.down = name
		}
	}

	timestamps := make([]string, 0, len(byTimestamp))
	for timestamp := range byTimestamp {
		timestamps = append(timestamps, timestamp)
	}
	sort.Strings(timestamps)

	for _, timestamp := range timestamps {
		comments := byTimestamp[timestamp]

		if len(comments) > 1 {
			names := make([]string, 0, len(comments))
			for _, files := range comments {
				if files.up != "" {
					names = append(names, files.up)
				} else {
					names = append(names, files.down)
				}
			}
			sort.Strings(names)
			errs = append(errs, fmt.Sprintf(
				"conflicting migrations: %s share timestamp prefix %q; bun keys migrations by the timestamp prefix only and ignores the name after it, so only one of them runs — regenerate one of them with a different timestamp",
				strings.Join(names, ", "), timestamp))
			continue
		}

		for comment, files := range comments {
			if files.up == "" {
				errs = append(errs, fmt.Sprintf("missing %s_%s.up.sql", timestamp, comment))
			}
			if files.down == "" {
				errs = append(errs, fmt.Sprintf("missing %s_%s.down.sql", timestamp, comment))
			}
		}
	}

	if len(errs) > 0 {
		return errors.New("migration file check failed:\n  - " + strings.Join(errs, "\n  - "))
	}
	return nil
}
