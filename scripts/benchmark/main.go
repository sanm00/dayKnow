// Run from the repository root with go run ./scripts/benchmark.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
)

type options struct {
	synthetic            bool
	size                 int
	manuals              bool
	reuseQuery           bool
	extended             bool
	keep, reuse          bool
	dir, output, history string
	file, names          string
	remote               config.Remote
	batch                int
	home, space, cases   string
	global, live, rerank bool
	k                    int
}

func main() {
	var o options
	var routing bool
	var split, mode string
	flag.BoolVar(&routing, "routing", false, "offline Smart acceptance and simulated model routing")
	flag.StringVar(&split, "documents", "", "offline Markdown suite: dev, accept or verify")
	flag.StringVar(&mode, "mode", "guided", "document retrieval: guided or smart")
	flag.BoolVar(&routing, "v10", false, "alias for --routing")
	flag.StringVar(&split, "v9", "", "alias for --documents")
	generate := flag.String("generate-cases", "", "write a new private TSV of published titles and IDs for manual review")
	check := flag.Bool("check-regression", false, "fail if Recall, MRR or Top1 drops versus --compare")
	maxP95 := flag.Int("max-p95-increase", -1, "maximum P95 increase in percent versus --compare (-1 disables)")
	flag.StringVar(&o.home, "home", os.Getenv("DAYKNOW_HOME"), "DayKnow home (defaults to ~/.dayknow)")
	flag.StringVar(&o.space, "space", "", "one real space")
	flag.BoolVar(&o.global, "default", false, "real default library")
	flag.StringVar(&o.cases, "cases", "", "real labels TSV with query and ids columns")
	flag.BoolVar(&o.live, "live", false, "allow provider calls for queries and synthetic fixtures (may incur charges)")
	flag.BoolVar(&o.rerank, "rerank", false, "also send existing rerank-authorized candidate snippets to Moark")
	flag.IntVar(&o.k, "k", 10, "top K (1-100)")
	flag.StringVar(&o.file, "providers", "", "trusted YAML profiles")
	flag.StringVar(&o.names, "provider", "", "comma-separated profile names")
	flag.IntVar(&o.batch, "batch-size", 8, "synthetic chunks per request (1-64)")
	flag.BoolVar(&o.keep, "keep", false, "retain synthetic library in .benchmark")
	flag.BoolVar(&o.reuse, "reuse", false, "reuse a retained synthetic library")
	flag.StringVar(&o.dir, "data-dir", "", "parent for retained synthetic runs")
	flag.StringVar(&o.output, "output", "", "new JSON or Markdown report (.json or .md)")
	flag.StringVar(&o.history, "compare", "", "compare against a previous single-run JSON report")
	flag.BoolVar(&o.extended, "extended", false, "include 96 bilingual paraphrases in synthetic evaluation")
	flag.BoolVar(&o.reuseQuery, "reuse-query", false, "reuse query embeddings within a live run (changes timing)")
	flag.BoolVar(&o.manuals, "docs", false, "offline bilingual DayKnow manual evaluation in a temporary library")
	flag.BoolVar(&o.synthetic, "v7", false, "alias for --synthetic")
	flag.BoolVar(&o.synthetic, "synthetic", false, "offline synthetic suite (312 positive and 24 negative queries)")
	flag.IntVar(&o.size, "size", 0, "synthetic corpus size (default 100)")
	flag.Parse()
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["routing"] || set["v10"] || set["documents"] || set["v9"] || set["mode"] {
		if flag.NArg() != 0 || !validOfflineFlags(set, routing, split, mode) {
			fmt.Fprintln(os.Stderr, "use --routing or --documents dev|accept|verify [--mode guided|smart], optionally with --output FILE.json")
			os.Exit(2)
		}
		if err := runOffline(routing, split, mode, o.output); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	sizeSet := set["size"]
	if set["synthetic"] && set["v7"] || (set["synthetic"] || set["v7"]) && !o.synthetic {
		fmt.Fprintln(os.Stderr, "select --synthetic once and without an explicit false value")
		os.Exit(2)
	}
	if sizeSet && (!o.synthetic || o.size == 0) {
		fmt.Fprintln(os.Stderr, "--size requires --synthetic and 100, 1000 or 10000")
		os.Exit(2)
	}
	if o.synthetic && !sizeSet {
		o.size = 100
	}
	if *generate != "" {
		valid := flag.NArg() == 0 && o.global != (o.space != "")
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "generate-cases", "home", "space", "default":
			default:
				valid = false
			}
		})
		if !valid {
			fmt.Fprintln(os.Stderr, "--generate-cases accepts only --home and exactly one of --space or --default")
			os.Exit(2)
		}
		if err := generateCases(context.Background(), o, *generate); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *maxP95 < -1 || ((*check || *maxP95 >= 0) && o.history == "") {
		fmt.Fprintln(os.Stderr, "regression checks require --compare and a nonnegative percentage or -1")
		os.Exit(2)
	}
	o.keep = o.keep || o.dir != "" || o.reuse
	if o.manuals && (o.cases != "" || o.keep || o.live || o.extended) || o.reuseQuery && !o.live || (o.keep || o.extended) && o.cases != "" || o.file != "" && (o.history != "" || strings.HasSuffix(o.output, ".md")) {
		flag.Usage()
		os.Exit(2)
	}
	if err := o.validateSynthetic(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	sidecar := ""
	if strings.HasSuffix(o.output, ".json") && o.history != "" {
		sidecar = strings.TrimSuffix(o.output, ".json") + ".md"
		if err := checkOutput(sidecar); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if err := checkOutput(o.output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if o.batch < 1 || o.batch > 64 || (o.file == "") != (o.names == "") || o.file != "" && !o.live || flag.NArg() != 0 || o.k < 1 || o.k > 100 || o.rerank && !o.live || o.global && o.space != "" || (o.cases != "") != (o.global || o.space != "") {
		flag.Usage()
		os.Exit(2)
	}
	var r any
	var e error
	if o.file != "" {
		r, e = compare(context.Background(), o)
	} else {
		var single report
		single, e = run(context.Background(), o)
		if e == nil && o.history != "" {
			e = single.compare(o.history)
			if e == nil {
				e = single.checkRegression(*check, *maxP95)
			}
			if e != nil {
				single.Passed = false
			}
		}
		r = single
	}
	if o.output != "" {
		e = errors.Join(e, saveReport(o.output, r))
		if sidecar != "" {
			e = errors.Join(e, saveReport(sidecar, r))
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

// These suites may only use fixed fixtures. Reject even explicitly supplied
// zero values for unrelated flags, including --live=false and --home.
func validOfflineFlags(set map[string]bool, routing bool, split, mode string) bool {
	n := len(set)
	if set["output"] {
		n--
	}
	if routing {
		return n == 1 && (set["routing"] || set["v10"])
	}
	if set["mode"] {
		n--
	}
	return n == 1 && (set["documents"] || set["v9"]) &&
		(mode == "guided" || mode == "smart") && (split == "dev" || split == "accept" || split == "verify")
}

func runOffline(routing bool, split, mode, output string) error {
	if output != "" && !strings.HasSuffix(output, ".json") {
		return errors.New("offline output must be a new .json file")
	}
	if err := checkOutput(output); err != nil {
		return err
	}
	ctx := context.Background()
	if routing {
		split, mode = "accept", "smart"
	}
	doc, err := documents(mode == "smart").run(ctx, split)
	if err != nil {
		return err
	}
	var result any = doc
	failures := doc.Failures
	if routing {
		routes, err := evaluateRouting(ctx, doc)
		if err != nil {
			return err
		}
		result, failures = routes, routes.Failures
	}
	if output != "" {
		if err := saveReport(output, result); err != nil {
			return err
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		return err
	}
	if len(failures) > 0 {
		return fmt.Errorf("%s %s threshold failures: %v", mode, split, failures)
	}
	return nil
}
