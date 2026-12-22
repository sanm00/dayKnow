package store

import (
	"strings"
	"testing"
)

func TestRelaxedBM25(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s := library(t, home, "docs")
	n := publish(t, s, Proposal{Content: "# Intro\n" + strings.Repeat("a", 350) + "数据库写锁需要短事务"})
	publish(t, library(t, home, "hidden"), Proposal{Content: "数据库写锁怎么处理"})
	publish(t, s, Proposal{Content: "SQL recovery guide"})
	for _, query := range []string{"数据库写锁怎么处理", "how do I perform SQL recovery?"} {
		o := SearchOptions{Query: query}
		h, e := s.Search(ctx, o)
		must(t, e)
		if len(h) != 1 {
			t.Fatal(query, h)
		}
		if h[0].ID == n.ID && !strings.Contains(h[0].Snippet, "写锁") {
			t.Fatal(h)
		}
		r, e := s.Hybrid(ctx, o, false)
		must(t, e)
		if r.Mode != "keyword" || len(r.Items) != 1 || r.Items[0].ID != h[0].ID {
			t.Fatal(r)
		}
	}
	publish(t, s, Proposal{Content: "数据库写锁怎么处理"})
	h, e := s.Search(ctx, SearchOptions{Query: "数据库写锁怎么处理"})
	must(t, e)
	if len(h) != 1 || h[0].ID == n.ID {
		t.Fatal("exact match diluted", h)
	}
}
