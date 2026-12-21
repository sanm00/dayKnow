package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode"

	"github.com/ncruces/go-sqlite3"
	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
	"github.com/tetratelabs/wazero"
	"golang.org/x/term"
)

type object map[string]any
type cli struct {
	home, scope, title, kind string
	json, rebuild            bool
	limit, budget            int
}

func main() {
	// Short CLI calls avoid recompiling SQLite WASM for every invocation.
	sqlite3.RuntimeConfig = wazero.NewRuntimeConfigInterpreter()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	c := &cli{}
	err := c.root().ExecuteContext(ctx)
	stop()
	if err == nil {
		return
	}
	code, name := 1, "failure"
	switch {
	case errors.Is(err, store.ErrInvalid):
		code, name = 2, "invalid_input"
	case errors.Is(err, store.ErrNotFound):
		code, name = 3, "not_found"
	case errors.Is(err, store.ErrConflict):
		code, name = 4, "conflict"
	}
	if c.json {
		json.NewEncoder(os.Stdout).Encode(object{"schema_version": 1, "ok": false, "error": object{"code": name, "message": err.Error()}})
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
func (c *cli) root() *cobra.Command {
	r := &cobra.Command{Use: "dk", Short: "DayKnow 本地知识库", SilenceErrors: true, SilenceUsage: true}
	r.PersistentFlags().StringVar(&c.home, "home", os.Getenv("DAYKNOW_HOME"), "知识库目录（默认 ~/.dayknow）")
	r.PersistentFlags().BoolVar(&c.json, "json", false, "结构化输出")
	r.SetFlagErrorFunc(func(_ *cobra.Command, e error) error { return fmt.Errorf("%w: %v", store.ErrInvalid, e) })
	add := func(use, help string, min, max int, scoped bool) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: help, Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < min || len(args) > max {
				return fmt.Errorf("%w: dk %s", store.ErrInvalid, use)
			}
			return nil
		}, RunE: c.run}
		if scoped {
			cmd.Flags().StringVar(&c.scope, "scope", "", "project, global 或 personal")
		}
		r.AddCommand(cmd)
		return cmd
	}
	add("init", "初始化知识库", 0, 0, false)
	a := add("add FILE|-", "提交 Markdown 草稿", 1, 1, true)
	a.Flags().StringVar(&c.title, "title", "", "默认取首行")
	a.Flags().StringVar(&c.kind, "type", "note", "知识类型")
	add("review [ID]", "列出草稿或在终端审核指定草稿", 0, 1, true)
	add("ls", "列出已发布知识", 0, 0, true)
	add("show ID", "读取笔记", 1, 1, true)
	add("search QUERY", "本地全文检索", 1, 1, true).Flags().IntVar(&c.limit, "limit", 10, "最大结果数")
	add("context [QUERY]", "生成带引用的上下文", 0, 1, false).Flags().IntVar(&c.budget, "budget", 1500, "最大字符数")
	add("index", "更新检索索引", 0, 0, true).Flags().BoolVar(&c.rebuild, "rebuild", false, "重新索引全部可见笔记")
	add("doctor", "检查配置和 SQLite FTS5", 0, 0, false)
	return r
}

func (c *cli) run(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	s, err := store.Open(ctx, store.Options{Home: c.home}, cmd.Name() == "init")
	if err != nil {
		return err
	}
	defer s.Close()
	var arg string
	if len(args) > 0 {
		arg = args[0]
	}
	var data any
	switch cmd.Name() {
	case "init":
		data = "知识库已初始化"
	case "doctor":
		_, err = s.Search(ctx, store.SearchOptions{Query: "dayknow"})
		data = "配置和 SQLite FTS5 可用"
	case "index":
		err = s.Index(ctx, c.scope, c.rebuild)
		data = "索引已更新"
	case "add":
		var b []byte
		if arg == "-" {
			b, err = io.ReadAll(os.Stdin)
		} else {
			b, err = os.ReadFile(arg)
		}
		if err != nil {
			return err
		}
		var n store.Note
		n, err = s.Propose(ctx, store.Proposal{Title: c.title, Type: c.kind, Scope: c.scope, Content: string(b)})
		n.Content = ""
		data = n
	case "show":
		data, err = s.Get(ctx, arg, c.scope)
	case "ls", "review":
		var notes []store.Note
		notes, err = s.List(ctx, c.scope, cmd.Name() == "review")
		if err != nil {
			return err
		}
		if arg != "" {
			for _, n := range notes {
				if n.ID != arg {
					continue
				}
				if c.json {
					return c.print(n)
				}
				return review(ctx, s, n)
			}
			return store.ErrNotFound
		}
		for i := range notes {
			notes[i].Content = ""
		}
		data = notes
	case "search":
		data, err = s.Search(ctx, store.SearchOptions{Query: arg, Limit: c.limit, Scope: c.scope})
	case "context":
		data, err = s.BuildContext(ctx, store.ContextOptions{Task: arg, Budget: c.budget})
	}
	if err != nil {
		return err
	}
	return c.print(data)
}

// Avoid executing terminal escape sequences from imported Markdown.
func safe(t string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, t)
}
func review(ctx context.Context, s *store.Store, n store.Note) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("请在交互终端审核")
	}
	fmt.Printf("%s [%s] %s\n%s\n\n输入 publish 确认发布，其他输入取消 > ", n.ID, n.Scope, safe(n.Title), safe(n.Content))
	line, e := bufio.NewReader(os.Stdin).ReadString('\n')
	if e != nil {
		return e
	}
	if strings.TrimSpace(line) != "publish" {
		fmt.Println("已保留草稿")
		return nil
	}
	if e = s.Approve(ctx, n); e != nil {
		return e
	}
	fmt.Println("已发布", n.ID)
	return nil
}
func (c *cli) print(v any) error {
	if c.json {
		return json.NewEncoder(os.Stdout).Encode(object{"schema_version": 1, "ok": true, "data": v, "warnings": []string{}})
	}
	show := func(n store.Note) { fmt.Printf("%s [%s] %s\n", n.ID, n.Scope, safe(n.Title)) }
	switch x := v.(type) {
	case []store.Note:
		for _, n := range x {
			show(n)
		}
	case store.Note:
		show(x)
		if x.Content != "" {
			fmt.Println(safe(x.Content))
		}
	case []store.Hit:
		for _, h := range x {
			show(h.Note)
			fmt.Println(safe(h.Snippet))
		}
	case store.ContextResult:
		fmt.Println(safe(x.Markdown))
	default:
		fmt.Println(x)
	}
	return nil
}
