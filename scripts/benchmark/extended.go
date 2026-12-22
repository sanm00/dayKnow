package main

import (
	"encoding/csv"
	"errors"
	"os"
	"strings"
)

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
