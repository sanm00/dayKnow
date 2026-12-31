package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/credentials"
	"gopkg.in/yaml.v3"
)

// ImportOptions controls local Markdown ingestion. The zero value scans recursively
// and deduplicates exact content in the destination scope.
type ImportOptions struct {
	Include, Exclude                 string
	cliImport                        bool
	Embed                            bool `json:"-"` // Explicit per invocation, never saved in sync plans.
	Sync                             bool
	Scope, Type                      string
	Tags                             []string
	DryRun, Shallow, AllowDuplicates bool
}

// A preview, failure or missing input carries no write receipt.
type ImportItem struct {
	*ReviewInfo
	Status string `json:"status,omitempty"`
	Path   string `json:"path"`
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (i *ImportItem) receipt(status string, info ReviewInfo) {
	i.Status, i.ReviewInfo = status, &info
}

type ImportReport struct {
	Missing   int              `json:"missing"`
	Embedding *ImportEmbedding `json:"embedding,omitempty"`
	DryRun    bool             `json:"dry_run"`
	Created   int              `json:"created"`
	Revised   int              `json:"revised"`
	Skipped   int              `json:"skipped"`
	Failed    int              `json:"failed"`
	Items     []ImportItem     `json:"items"`
}

// Publications update SQLite. Previews never write or contact model services.
func ImportFiles(ctx context.Context, lib Options, paths []string, o ImportOptions) (ImportReport, error) {
	o.cliImport = true
	if !o.DryRun {
		db, err := Open(ctx, lib, false)
		if err != nil {
			return ImportReport{}, err
		}
		defer db.Close()
		return db.Import(ctx, paths, o)
	}
	s, e := openLibrary(ctx, lib, false)
	if e != nil {
		return ImportReport{}, e
	}
	return s.Import(ctx, paths, o)
}

type syncPlan struct {
	// Approved source hash must agree with the last successful scan.
	// An empty digest indicates a confirmed missing file.
	Observed map[string]string `json:",omitempty"`
	Files    map[string]string `json:",omitempty"`
	Paths    []string
	Options  ImportOptions
}

type sourceRecord struct {
	id, revision, digest, status string
	info                         ReviewInfo
}
type contentRecord struct {
	id, status string
	info       ReviewInfo
}
type batch struct {
	ctx       context.Context
	policy    config.Review
	titles    map[string][]titleRecord
	published []Note
	store     *Store
	opt       ImportOptions
	key, home string
	sources   map[string]sourceRecord
	contents  map[string]contentRecord
	report    ImportReport
}

func (s *Store) Import(ctx context.Context, paths []string, o ImportOptions) (ImportReport, error) {
	if err := s.singleTarget(); err != nil {
		return ImportReport{}, err
	}
	if len(paths) == 0 && !o.Sync {
		return ImportReport{}, ErrInvalid
	}
	if o.Scope == "" {
		o.Scope = "project"
	}
	keys, e := s.scopes(o.Scope)
	if e != nil {
		return ImportReport{}, e
	}
	if o.Embed {
		if o.Scope != "project" {
			return ImportReport{}, fmt.Errorf("%w: --embed requires -space NAME", ErrInvalid)
		}
		if !o.DryRun && (!s.Config.Remote.Enabled || s.spaceGrant(keys[0]) == "") {
			return ImportReport{}, fmt.Errorf("%w: enable remote and run dk authorize -space NAME --embed first", ErrInvalid)
		}
	}
	home, e := filepath.EvalSymlinks(s.home)
	if e != nil {
		return ImportReport{}, e
	}
	b := batch{
		ctx: ctx, store: s, opt: o, key: keys[0], home: home, titles: map[string][]titleRecord{},
		sources: make(map[string]sourceRecord), contents: make(map[string]contentRecord),
		report: ImportReport{DryRun: o.DryRun, Items: []ImportItem{}},
	}
	run := func() error {
		policy, err := s.reviewPolicy()
		if err != nil {
			return err
		}
		b.policy = policy
		if o.Embed && !o.DryRun {
			if s.spaceGrant(b.key) == "" {
				return ErrConflict
			}
			b.report.Embedding = &ImportEmbedding{}
		}
		syncFile := filepath.Join(s.home, "sync", b.key+".json")
		remember := o.Sync && !o.DryRun
		var previous map[string]string
		if o.Sync && len(paths) == 0 {
			raw, err := os.ReadFile(syncFile)
			if err != nil {
				return fmt.Errorf("%w: specify import paths for first sync: %v", ErrInvalid, err)
			}
			var saved syncPlan
			if err = json.Unmarshal(raw, &saved); err != nil || len(saved.Paths) == 0 {
				return ErrInvalid
			}
			previous = saved.Files
			paths = saved.Paths
			o.Shallow, o.AllowDuplicates, o.Type, o.Tags = saved.Options.Shallow, saved.Options.AllowDuplicates, saved.Options.Type, saved.Options.Tags
			o.Include, o.Exclude = saved.Options.Include, saved.Options.Exclude
			b.opt = o
		}

		for _, pattern := range []string{o.Include, o.Exclude} {
			if _, e := filepath.Match(pattern, ""); e != nil {
				return fmt.Errorf("%w: invalid import pattern", ErrInvalid)
			}
		}
		// Pending revisions take precedence over their published versions.
		for _, dir := range []string{"notes", archiveDir, "drafts"} {
			entries, e := os.ReadDir(filepath.Join(home, dir, b.key))
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return e
			}
			for _, entry := range entries {
				if e = ctx.Err(); e != nil {
					return e
				}
				id, ok := strings.CutSuffix(entry.Name(), ".md")
				if !ok || !validID.MatchString(id) {
					continue
				}
				n, e := s.read(dir, b.key, id)
				if e != nil {
					return fmt.Errorf("cannot verify %s/%s: %w", dir, id, e)
				}
				digest := hash([]byte(n.Content))
				if dir != archiveDir {
					b.trackTitle(n, digest)
				}
				if n.SourceKey != "" {
					b.sources[n.SourceKey] = sourceRecord{id, n.Revision, n.SourceHash, n.Status, n.ReviewInfo}
				}
				if !o.AllowDuplicates && n.Owner == OwnerUser {
					b.contents[digest] = contentRecord{id, n.Status, n.ReviewInfo}
				}
			}
		}
		for _, path := range paths {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e := b.walk(ctx, path); e != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				b.failure(path, e)
			}
		}
		files := map[string]string{}
		observed := map[string]string{}
		if o.Sync {
			for _, item := range b.report.Items {
				if item.Action != "duplicate" && item.ID != "" {
					files[item.Path] = item.ID
					if rec, ok := b.sources[hash([]byte(item.Path))]; ok && rec.id == item.ID {
						observed[item.ID] = rec.digest
					}
				}
			}
			// Incomplete scans cannot establish absence.
			if b.report.Failed == 0 {
				for _, path := range slices.Sorted(maps.Keys(previous)) {
					if _, ok := files[path]; ok {
						continue
					}
					if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
						b.report.Missing++
						b.report.Items = append(b.report.Items, ImportItem{Path: path, ID: previous[path], Action: "missing"})
						files[path] = previous[path]
						observed[previous[path]] = ""
					}
				}
			}
		}
		if b.report.Embedding != nil {
			if err := b.planEmbeddings(); err != nil {
				return err
			}
		}
		if remember && b.report.Failed == 0 {
			roots := make([]string, len(paths))
			for i, path := range paths {
				p, e := filepath.Abs(path)
				if e != nil {
					return e
				}
				roots[i] = p
			}
			raw, e := json.Marshal(syncPlan{Paths: roots, Options: o, Files: files, Observed: observed})
			if e != nil {
				return e
			}
			return write(syncFile, raw, true)
		}
		return nil
	}
	if o.DryRun {
		e = run()
	} else if o.Embed {
		e = s.mutate(ctx, run)
	} else {
		e = s.publishing(ctx, func(view *Store) error {
			b.store = view
			return run()
		})
	}
	if e == nil {
		for _, n := range b.published {
			if ctx.Err() != nil {
				return b.report, ctx.Err()
			}
			current, err := s.Get(ctx, n.ID, n.Scope)
			if err != nil || current.Revision != n.Revision || s.spaceGrant(b.key) == "" || !s.allowed(current, "embed") {
				b.report.Embedding.Excluded++
				continue
			}
			count, err := s.embedNote(ctx, current)
			b.report.Embedding.Ready += count
			if err != nil {
				b.report.Embedding.Failed++
			}
		}
	}
	return b.report, e
}

func (b *batch) failure(path string, e error) {
	b.report.Failed++
	b.report.Items = append(b.report.Items, ImportItem{Path: path, Action: "error", Error: e.Error()})
}
func markdown(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	}
	return false
}
func (b *batch) walk(ctx context.Context, path string) error {
	info, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !info.IsDir() && (!info.Mode().IsRegular() || !markdown(path)) {
		return fmt.Errorf("expected Markdown file or directory")
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	root, e := filepath.EvalSymlinks(abs)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(b.home, root)
	if e != nil {
		return e
	}
	if filepath.IsLocal(rel) {
		return fmt.Errorf("cannot import the DayKnow data directory")
	}
	base := root
	if !info.IsDir() {
		base = filepath.Dir(root)
	}
	return filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			b.failure(file, err)
			return nil
		}
		if file != root && (file == b.home || strings.HasPrefix(d.Name(), ".")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if file != root && b.opt.Shallow {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !markdown(file) {
			return nil
		}
		include, _ := filepath.Match(b.opt.Include, d.Name())
		exclude, _ := filepath.Match(b.opt.Exclude, d.Name())
		if b.opt.Include != "" && !include || exclude {
			return nil
		}
		name, e := filepath.Rel(base, file)
		if e != nil {
			return e
		}
		if e = b.file(file, filepath.ToSlash(name)); e != nil {
			b.failure(file, e)
		}
		return nil
	})
}

// Read only descriptive fields. Keep the original bytes, including unknown
// front matter, so a note can be reviewed without discarding user data.
func parseImport(data []byte, name string, o ImportOptions) (Proposal, error) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return Proposal{}, errors.New("expected UTF-8 text")
	}
	text := strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff")
	if credentials.IsCredential(text) {
		return Proposal{}, ErrInvalid
	}
	var meta struct {
		Title, Type string
		Tags        yaml.Node
	}
	if strings.HasPrefix(text, "---\n") {
		header, body, end := strings.Cut(text[3:]+"\n", "\n---\n")
		if end {
			if yaml.Unmarshal([]byte(header), &meta) != nil {
				return Proposal{}, errors.New("invalid YAML front matter")
			}
			text = body
		}
	}
	if strings.TrimSpace(text) == "" {
		return Proposal{}, errors.New("empty Markdown")
	}
	p := Proposal{Owner: OwnerUser, Content: string(data), Scope: o.Scope, Title: strings.TrimSpace(meta.Title), Type: meta.Type}
	if o.Type != "" {
		p.Type = o.Type
	}
	if p.Type == "" {
		p.Type = "note"
	}
	if p.Title == "" {
		for line := range strings.SplitSeq(text, "\n") {
			if title, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(title) != "" {
				p.Title = strings.TrimSpace(title)
				break
			}
		}
		if p.Title == "" {
			p.Title = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
		}
	}
	var tags []string
	switch meta.Tags.Kind {
	case 0:
	case yaml.ScalarNode:
		tags = strings.Split(meta.Tags.Value, ",")
	case yaml.SequenceNode:
		if meta.Tags.Decode(&tags) != nil {
			return Proposal{}, errors.New("invalid tags")
		}
	default:
		return Proposal{}, errors.New("invalid tags")
	}
	for _, tag := range append(tags, o.Tags...) {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(p.Tags, tag) {
			p.Tags = append(p.Tags, tag)
		}
	}
	return p, nil
}

func (b *batch) file(file, name string) error {
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	current, e := f.Stat()
	if e != nil {
		return e
	}
	original, e := os.Lstat(file)
	if e != nil {
		return e
	}
	if !current.Mode().IsRegular() || !os.SameFile(current, original) {
		return errors.New("source is no longer a regular file")
	}
	data, e := io.ReadAll(f)
	if e != nil {
		return e
	}
	source, digest := hash([]byte(file)), hash(data)
	prev, known := b.sources[source]
	item := ImportItem{Path: file, ID: prev.id}
	switch {
	case known && prev.digest == digest:
		item.Action = "unchanged"
		if !b.opt.DryRun {
			item.receipt(prev.status, prev.info)
		}
	case known && prev.status != "published":
		return fmt.Errorf("%w: %s is %s", ErrConflict, prev.id, prev.status)
	case !known && !b.opt.AllowDuplicates:
		if match, ok := b.contents[digest]; ok {
			item.ID = match.id
			if !b.opt.DryRun {
				item.receipt(match.status, match.info)
			}
			item.Action = "duplicate"
		}
	}
	if item.Action != "" {
		b.report.Skipped++
		b.report.Items = append(b.report.Items, item)
		return nil
	}
	p, e := parseImport(data, name, b.opt)
	if e != nil {
		return e
	}
	var previous *Note
	if known {
		// Preserve locally maintained context that cannot be set by input files.
		old, e := b.store.load(b.key, prev.id, false)
		if e != nil {
			return e
		}
		if old.Revision != prev.revision {
			return ErrConflict
		}
		previous = &old
		p.Owner = old.Owner
		p.Task, p.Commit, p.Files, p.ReviewAfter, p.Pinned = old.Task, old.Commit, old.Files, old.ReviewAfter, old.Pinned
	}
	n := Note{Origin: "import", Proposal: p, Source: name, SourceKey: source, SourceHash: digest, ID: prev.id, Base: prev.revision}
	if !b.opt.DryRun {
		if !known {
			var id [16]byte
			rand.Read(id[:])
			n.ID = fmt.Sprintf("%x", id)
		}
		conflict := slices.ContainsFunc(b.titles[n.Owner+"/"+titleKey(n.Title)], func(record titleRecord) bool {
			return record.id != n.ID && record.digest != digest
		})
		saved, err := b.store.submitLocked(b.ctx, b.key, n, false, b.policy, previous, conflict)
		if err != nil {
			return err
		}
		item.receipt(saved.Status, saved.ReviewInfo)
		if previous != nil && saved.Status == "published" {
			key := previous.Owner + "/" + titleKey(previous.Title)
			b.titles[key] = slices.DeleteFunc(b.titles[key], func(r titleRecord) bool { return r.id == n.ID })
		}
		b.trackTitle(n, digest)
		// Only unchanged CLI imports qualify for interactive group approval.
		if b.opt.cliImport && saved.Status == "draft" && saved.ReviewMode == "manual" {
			if e = write(b.store.path("imports", b.key, n.ID), []byte(saved.Revision), true); e != nil {
				return e
			}
		}
	}
	if known {
		item.Action = "revise"
		b.report.Revised++
	} else {
		item.Action = "create"
		b.report.Created++
	}
	item.ID = n.ID
	var info ReviewInfo
	if item.ReviewInfo != nil {
		info = *item.ReviewInfo
	}
	b.sources[source] = sourceRecord{n.ID, "", digest, item.Status, info}
	b.contents[digest] = contentRecord{n.ID, item.Status, info}
	b.report.Items = append(b.report.Items, item)
	return nil
}

// ReviewableImport binds group review to the exact bytes originally imported.
// Edited, rejected, generated and conflicting drafts need individual review.
func (s *Store) ReviewableImport(ctx context.Context, n Note) bool {
	if n.Status != "draft" || n.SourceKey == "" || n.Reason != "" || len(s.keys) != 1 || s.keys[0] != n.owner {
		return false
	}
	b, e := os.ReadFile(s.path("imports", n.owner, n.ID))
	if e != nil || string(b) != n.Revision {
		return false
	}
	current, e := s.Get(ctx, n.ID, n.Scope)
	if n.Base == "" {
		return errors.Is(e, ErrNotFound)
	}
	return e == nil && current.Revision == n.Base
}

// Include prior files in the same import without rescanning the entire library.
// Both the published note and a pending draft may reserve the same title.
type titleRecord struct{ id, digest string }

func (b *batch) trackTitle(n Note, digest string) {
	if b.policy.Mode == "smart" && b.policy.DetectConflict {
		key := n.Owner + "/" + titleKey(n.Title)
		b.titles[key] = append(b.titles[key], titleRecord{n.ID, digest})
	}
}
