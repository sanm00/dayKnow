package main

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
)

// Generate local seeds only. A human should rewrite titles as realistic queries
// and verify the expected IDs before using the file for evaluation.
func generateCases(ctx context.Context, o options, path string) error {
	if !strings.HasSuffix(path, ".tsv") || o.global == (o.space != "") {
		return errors.New("choose a .tsv path and one scope")
	}
	opt := store.Options{Home: o.home}
	if !o.global {
		opt.Spaces = []string{o.space}
	}
	s, err := store.Open(ctx, opt, false)
	if err != nil {
		return err
	}
	defer s.Close()
	notes, err := s.List(ctx, "", false)
	if err != nil {
		return err
	}
	rows := [][]string{{"query", "ids"}}
	for _, n := range notes {
		title := strings.Join(strings.Fields(n.Title), " ")
		if n.Freshness != "current" || title == "" {
			continue
		}
		// Avoid spreadsheet formulas in exported note titles.
		if strings.ContainsRune("=+-@", rune(title[0])) {
			title = "'" + title
		}
		rows = append(rows, []string{title, n.ID})
	}
	if len(rows) == 1 {
		return errors.New("no current published notes in this scope")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	w.Comma = '\t'
	if err = errors.Join(w.WriteAll(rows), f.Close()); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%d local cases. Rewrite title queries and review IDs before evaluation.\n", len(rows)-1)
	return nil
}
