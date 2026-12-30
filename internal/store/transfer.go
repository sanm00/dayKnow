package store

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Only create new destinations. A failed copy is removed, never merged into
// an existing library. Backup and restore deliberately omit derived indexes.
func newDirectory(dst string, copyFiles func(string) error) error {
	if dst == "" {
		return ErrInvalid
	}
	if err := os.Mkdir(dst, 0700); err != nil {
		return err
	}
	if err := copyFiles(dst); err != nil {
		os.RemoveAll(dst)
		return err
	}
	return nil
}

func copyLibrary(ctx context.Context, src, dst string, rebuild bool) error {
	base, e := filepath.EvalSymlinks(src)
	if e != nil {
		return e
	}
	base, e = filepath.Abs(base)
	if e != nil {
		return e
	}
	dest, e := filepath.Abs(dst)
	if e != nil {
		return e
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(dest))
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(base, parent)
	if e != nil || filepath.IsLocal(rel) {
		return fmt.Errorf("%w: choose a destination outside the library", ErrInvalid)
	}
	return newDirectory(dest, func(dir string) error {
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if path == base {
				return nil
			}
			name, e := filepath.Rel(base, path)
			if e != nil {
				return e
			}
			root, _, nested := strings.Cut(name, string(filepath.Separator))
			// Project bindings describe paths on this machine. Restored libraries
			// require explicit local confirmation before project writes resume.
			switch root {
			case "config.yaml", "spaces.json", "space-audit.jsonl":
				if nested || d.IsDir() {
					return ErrInvalid
				}
			case "notes", "drafts", "decisions", "deleting", archiveDir, "approvals", "grants", "imports", "sync", "rechecks", "history":
				if !nested && !d.IsDir() {
					return ErrInvalid
				}
			default:
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%w: unsafe file %q", ErrInvalid, name)
			}
			if strings.HasPrefix(d.Name(), ".pending-") {
				return nil
			}
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			return writeNew(filepath.Join(dir, name), b)
		})
		if err != nil {
			return err
		}
		if !rebuild {
			_, err = openLibrary(ctx, Options{Home: dir}, false)
			return err
		}
		db, err := Open(ctx, Options{Home: dir}, false)
		if err != nil {
			return err
		}
		defer db.Close()
		owners, err := os.ReadDir(filepath.Join(dir, "notes"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, owner := range owners {
			k := owner.Name()
			if !owner.IsDir() || !(projectID.MatchString(k) || k == "global" || k == "personal") {
				return ErrInvalid
			}
			// List deliberately hides unapproved files. A restore must not
			// silently lose published notes with broken approval receipts.
			files, err := os.ReadDir(filepath.Join(dir, "notes", k))
			if err != nil {
				return err
			}
			for _, file := range files {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				id, ok := strings.CutSuffix(file.Name(), ".md")
				if !ok || !validID.MatchString(id) {
					continue
				}
				if _, err = db.load(k, id, false); err != nil {
					return fmt.Errorf("%w: cannot verify published note %s", ErrConflict, id)
				}
			}
			db.keys = []string{k}
			if err = db.Index(ctx, scopeName(k), true); err != nil {
				return err
			}
		}
		return nil
	})
}

// BackupLibrary copies source files even if the derived SQLite index cannot open.
func BackupLibrary(ctx context.Context, opts Options, dst string) error {
	s, e := openLibrary(ctx, opts, false)
	if e != nil {
		return e
	}
	return s.Backup(ctx, dst)
}
func (s *Store) Backup(ctx context.Context, dst string) error {
	return s.mutate(ctx, func() error { return copyLibrary(ctx, s.home, dst, false) })
}

func Restore(ctx context.Context, src, dst string) error {
	if src == "" || dst == "" {
		return ErrInvalid
	}
	source, err := openLibrary(ctx, Options{Home: src}, false)
	if err != nil {
		return err
	}
	return copyLibrary(ctx, source.home, dst, true)
}

// Export writes approved Markdown bodies only. No library permissions travel with them.
func (s *Store) Export(ctx context.Context, scope, dst string) (int, error) {
	return s.ExportSelected(ctx, scope, dst, "markdown", NoteFilter{}, false)
}
func (s *Store) ExportSelected(ctx context.Context, scope, dst, format string, f NoteFilter, dry bool) (int, error) {
	if format != "markdown" && format != "json" {
		return 0, ErrInvalid
	}
	notes, e := s.List(ctx, scope, false)
	if e != nil {
		return 0, e
	}
	notes = f.Select(notes)
	if dry {
		return len(notes), nil
	}
	e = newDirectory(dst, func(dir string) error {
		if format == "json" {
			b, err := json.MarshalIndent(append([]Note{}, notes...), "", "  ")
			if err != nil {
				return err
			}
			return writeNew(filepath.Join(dir, "notes.json"), b)
		}
		for _, n := range notes {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := writeNew(filepath.Join(dir, n.ID+".md"), []byte(n.Content)); err != nil {
				return err
			}
		}
		return nil
	})
	return len(notes), e
}
