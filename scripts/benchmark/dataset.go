package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
)

const fixturePath = "internal/store/testdata/retrieval.tsv"

type question struct {
	query string
	ids   []string
}

func load(ctx context.Context, s *store.Store, o options, synthetic bool) ([]question, error) {
	f, e := os.Open(o.cases)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	rd := csv.NewReader(f)
	rd.Comma = '\t'
	rows, e := rd.ReadAll()
	if e != nil {
		return nil, e
	}
	header := []string{"query", "ids"}
	if synthetic {
		header = []string{"id", "body", "query"}
	}
	if len(rows) < 2 || !slices.Equal(rows[0], header) {
		return nil, errors.New("missing TSV cases or invalid header")
	}
	var qs []question
	for i, row := range rows[1:] {
		if synthetic {
			id := strings.Repeat("0", 30) + row[0]
			if o.reuse {
				n, err := s.Get(ctx, id, "project")
				if err != nil || n.Content != row[1] || n.Title != row[1] {
					return nil, errors.New("retained data does not match fixture")
				}
				qs = append(qs, question{row[2], []string{id}})
				continue
			}
			n, err := s.EvaluationDraft(id, row[1])
			if err != nil {
				return nil, err
			}
			if err = s.Approve(ctx, n); err != nil {
				return nil, err
			}
			if o.live {
				if err = s.Authorize(ctx, n, "embed", false); err != nil {
					return nil, err
				}
				if o.rerank {
					if err = s.Authorize(ctx, n, "rerank", false); err != nil {
						return nil, err
					}
				}
			}
			qs = append(qs, question{row[2], []string{n.ID}})
		} else {
			q := question{query: strings.TrimSpace(row[0])}
			for _, id := range strings.Split(row[1], ",") {
				id = strings.TrimSpace(id)
				if id == "" || q.query == "" || slices.Contains(q.ids, id) {
					return nil, fmt.Errorf("invalid case %d", i+1)
				}
				q.ids = append(q.ids, id)
			}
			qs = append(qs, q)
		}
	}
	return qs, nil
}

// Keep the original 24 questions first so rank positions remain meaningful.
func extend(qs []question) ([]question, error) {
	f, e := os.Open("internal/store/testdata/paraphrases.tsv")
	if e != nil {
		return nil, e
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.Comma = '\t'
	reader.FieldsPerRecord = 5
	rows, e := reader.ReadAll()
	if e != nil {
		return nil, e
	}
	if len(rows) != len(qs)+1 {
		return nil, errors.New("unexpected paraphrase count")
	}
	for i, row := range rows[1:] {
		if strings.Repeat("0", 30)+row[0] != qs[i].ids[0] {
			return nil, errors.New("paraphrase target mismatch")
		}
		for _, query := range row[1:] {
			if strings.TrimSpace(query) == "" {
				return nil, errors.New("empty paraphrase")
			}
			qs = append(qs, question{query, qs[i].ids})
		}
	}
	return qs, nil
}
func baseline(qs []question, notes []store.Note, o options, synthetic bool) string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	enc.Encode([]any{"dayknow-v1", o.k, o.rerank, o.batch})
	if o.synthetic {
		enc.Encode([]any{"v7", syntheticGroups, negatives})
	}
	for _, q := range qs {
		enc.Encode([]any{q.query, q.ids})
	}
	slices.SortFunc(notes, func(a, b store.Note) int { return strings.Compare(a.ID, b.ID) })
	for _, n := range notes {
		enc.Encode([]any{n.ID, n.Proposal})
		if !synthetic {
			enc.Encode(n.Revision)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
