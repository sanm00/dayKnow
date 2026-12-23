package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/store"
)

//go:embed testdata/synthetic.tsv
var syntheticFixture string

// No answer is expected. Include plausible but absent concepts and some
// near misses that share a word with the corpus, not just random strings.
var negatives = []string{
	"量子退火", "火星轨道", "海洋潮汐", "细胞分裂", "水稻育种", "电路焊接",
	"lunar eclipse", "orchestral tuning", "coral reef", "stellar spectroscopy", "turbine bearings", "paper folding",
	"未定义图形渲染器", "图像锐化算法", "蓝牙音频编码", "键盘布局切换", "打印机队列墨盒", "显卡驱动安装",
	"unsupportedPrinterModel", "bluetooth_audio_codec", "pixel shaders", "ethernet cabling", "thermal printer calibration", "satellite image processing",
}

var syntheticGroups = []string{"natural", "cross_language", "identifier", "variant"}

func (o options) validateSynthetic() error {
	if !o.synthetic && o.size == 0 {
		return nil
	}
	sizeOK := o.size == 100 || o.size == 1000 || o.size == 10000
	remote := o.live || o.rerank || o.file != "" || o.remote.Enabled || o.reuseQuery || o.names != ""
	real := o.cases != "" || o.global || o.space != ""
	if !o.synthetic || !sizeOK || remote || real || o.extended || o.manuals || o.keep || o.reuse || o.dir != "" {
		return errors.New("--synthetic is offline and isolated, with --size 100, 1000 or 10000")
	}
	return nil
}

func addSynthetic(ctx context.Context, s *store.Store, qs []question, size int) ([]question, error) {
	rows := csv.NewReader(strings.NewReader(syntheticFixture))
	rows.Comma = '\t'
	rows.FieldsPerRecord = 6
	records, err := rows.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) != 49 || len(qs) != 120 {
		return nil, errors.New("unexpected v7 fixture size")
	}
	add := func(i int, title, body string) (string, error) {
		// Reserve a separate ID range from the original 24 fixtures.
		n, err := s.EvaluationDocument(fmt.Sprintf("7%031x", i), title, body)
		if err != nil {
			return "", err
		}
		return n.ID, s.Approve(ctx, n)
	}
	for i, row := range records[1:] {
		id, e := add(i, row[0], "# "+row[0]+"\n"+row[1])
		if e != nil {
			return nil, e
		}
		for _, q := range row[2:] {
			qs = append(qs, question{q, []string{id}})
		}
	}
	// Repeated operational vocabulary creates competition for partial matches.
	topics := []string{"连接", "队列", "日志", "空间", "数据", "服务", "配置", "任务", "cache", "backup", "request", "session", "database", "error", "worker", "release"}
	for i := len(records) - 1; i < size-24; i++ {
		topic := topics[i%len(topics)]
		title := fmt.Sprintf("Runbook %d · %s", i, topic)
		body := fmt.Sprintf("## Operations\n%s report for zone%d, batch %d.\n", topic, i%37, i)
		switch i % 3 {
		case 0:
			body += fmt.Sprintf("~~~yaml\nregion: zone%d\nreplicas: %d\n~~~", i%37, i%7+1)
		case 1:
			body += fmt.Sprintf("## 故障记录\n第 %d 次巡检，已确认节点状态正常。", i)
		case 2:
			body += fmt.Sprintf("~~~go\nfunc check%d() bool { return true }\n~~~", i)
		}
		if i%100 == 49 {
			body += strings.Repeat("\nAdditional diagnostic details for deployment operators.", 60)
		}
		if _, e := add(i, title, body); e != nil {
			return nil, e
		}
	}
	return qs, nil
}

type groupScore struct {
	Count, Found, First int
}

type syntheticScore struct {
	Groups             map[string]groupScore
	Missed             []int
	NegativeCases      int
	FalsePositives     []int
	FalsePositiveRate  float64
	AllocBytesPerQuery uint64
}

// Only the canonical corpus and K have release thresholds.
func (r report) checkSynthetic() error {
	if r.Notes != 100 || r.K != 10 {
		return nil
	}
	g := r.Modes["guided"]
	if g.Recall < .95 || g.Top1 < .85 || g.MRR < .90 || g.V7 == nil || g.V7.FalsePositiveRate > .125 {
		return fmt.Errorf("guided regression: recall %.4f top1 %.4f MRR %.4f details %+v", g.Recall, g.Top1, g.MRR, g.V7)
	}
	return nil
}

func evaluateSynthetic(ctx context.Context, s *store.Store, mode string, k int, m *score, allocated uint64) error {
	v := &syntheticScore{Groups: map[string]groupScore{}, NegativeCases: len(negatives), AllocBytesPerQuery: allocated / uint64(m.Valid)}
	for i, rank := range m.Ranks {
		name := "legacy"
		if i >= 120 {
			name = syntheticGroups[(i-120)%len(syntheticGroups)]
		}
		g := v.Groups[name]
		g.Count++
		if rank > 0 {
			g.Found++
		} else {
			v.Missed = append(v.Missed, i+1)
		}
		if rank == 1 {
			g.First++
		}
		v.Groups[name] = g
	}
	for i, q := range negatives {
		res, e := retrieve(ctx, s, mode, store.SearchOptions{Query: q, Limit: k})
		if e != nil {
			return e
		}
		if len(res.Items) > 0 {
			v.FalsePositives = append(v.FalsePositives, i+1)
		}
	}
	v.FalsePositiveRate = float64(len(v.FalsePositives)) / float64(v.NegativeCases)
	m.V7 = v
	return nil
}

func libraryDir(o options) (string, func(), error) {
	if !o.keep {
		d, e := os.MkdirTemp("", "dk-benchmark-*")
		return d, func() { os.RemoveAll(d) }, e
	}
	base := o.dir
	if base == "" {
		base = ".benchmark"
	}
	raw, e := os.ReadFile(fixturePath)
	if e != nil {
		return "", nil, e
	}
	cfg := o.remote
	if !cfg.Enabled {
		cfg = config.Default().Remote
	}
	key := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(raw, "\x00%#v/%t/%t", cfg, o.live, o.rerank)))
	dir := filepath.Join(base, key)
	marker := filepath.Join(dir, ".fixture")
	if o.reuse {
		b, err := os.ReadFile(marker)
		if err != nil || string(b) != key {
			return "", nil, errors.New("no matching retained library; run --keep with the same models and modes first")
		}
	} else {
		if err := os.MkdirAll(base, 0700); err != nil {
			return "", nil, err
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return "", nil, fmt.Errorf("create benchmark library (use --reuse for existing data): %w", err)
		}
		if err := os.WriteFile(marker, []byte(key), 0600); err != nil {
			return "", nil, err
		}
	}
	return dir, func() {}, nil
}
