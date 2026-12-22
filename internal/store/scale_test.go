package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Explicit opt-in: the full run writes tens of thousands of synthetic files.
func TestScale(t *testing.T) {
	if os.Getenv("DK_SCALE") != "1" {
		t.Skip("set DK_SCALE=1 to run the scale benchmark")
	}
	for _, size := range []int{100, 1000, 10000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			ctx := t.Context()
			db := library(t, t.TempDir(), "scale")
			src := t.TempDir()
			for i := range size {
				body := fmt.Sprintf("# 事务记录 %d\nSQLite 写锁与并发控制 topic%d item%d\n", i, i%100, i)
				must(t, os.WriteFile(filepath.Join(src, fmt.Sprintf("%05d.md", i)), []byte(body), 0600))
			}
			start := time.Now()
			r, e := db.Import(ctx, []string{src}, ImportOptions{Sync: true})
			must(t, e)
			if r.Created != size || r.Failed != 0 {
				t.Fatal("import counts", r.Created, r.Failed)
			}
			imported := time.Since(start)
			start = time.Now()
			for _, item := range r.Items {
				n, e := db.Draft(ctx, item.ID, "")
				must(t, e)
				must(t, db.Approve(ctx, n))
			}
			approved := time.Since(start)
			start = time.Now()
			r, e = db.Import(ctx, nil, ImportOptions{Sync: true})
			must(t, e)
			if r.Skipped != size || r.Failed != 0 {
				t.Fatal("sync counts", r.Skipped, r.Failed)
			}
			syncTime := time.Since(start)
			start = time.Now()
			must(t, db.Index(ctx, "", true))
			rebuild := time.Since(start)
			var rows int
			must(t, db.db.QueryRow("SELECT count(*) FROM docs").Scan(&rows))
			if rows != size {
				t.Fatal(rows)
			}
			var times, guided []time.Duration
			for i := range 100 {
				q := fmt.Sprintf("写锁 topic%d", i)
				start = time.Now()
				hits, e := db.Search(ctx, SearchOptions{Query: q})
				must(t, e)
				times = append(times, time.Since(start))
				start = time.Now()
				ranked, _, _, e := db.Guided(ctx, SearchOptions{Query: q}, true)
				must(t, e)
				guided = append(guided, time.Since(start))
				if len(ranked) != len(hits) {
					t.Fatal(q, len(ranked))
				}
				if len(hits) != min(10, size/100) {
					t.Fatal(q, len(hits))
				}
			}
			slices.Sort(times)
			slices.Sort(guided)
			start = time.Now()
			missing, _, _, e := db.Guided(ctx, SearchOptions{Query: "nonexistent"}, true)
			must(t, e)
			if len(missing) != 0 {
				t.Fatal("unexpected match")
			}
			t.Logf("N=%d guided_p95=%v typo_miss=%v", size, guided[94], time.Since(start))
			t.Logf("N=%d import=%v publish=%v sync=%v rebuild=%v keyword_p95=%v", size, imported, approved, syncTime, rebuild, times[94])
		})
	}
}
