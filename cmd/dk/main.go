package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	dk "github.com/sanm00/dayKnow"
	"github.com/sanm00/dayKnow/internal/agent"
	"github.com/sanm00/dayKnow/internal/tui"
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

var errStopReview = errors.New("review stopped")

type object map[string]any
type cli struct {
	probe, usePolicy                bool
	embedding                       store.EmbedOptions
	partial                         *store.EmbedReport
	archived, batch, links          bool
	tokens                          int
	stale                           bool
	hybrid, rerank, embed, revoke   bool
	rev, file, task, commit, date   string
	pin, draft, yes, restore, trash bool
	tags, files                     []string

	spaces                   []string
	global, personal         bool
	home, scope, title, kind string
	json, rebuild            bool
	limit, budget            int
}

func main() {
	// Short CLI calls avoid recompiling SQLite WASM for every invocation.
	sqlite3.RuntimeConfig = wazero.NewRuntimeConfigInterpreter()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	c := &cli{}
	for _, a := range os.Args[1:] {
		if a == "--" {
			break
		}
		if a == "--json" || a == "--json=true" {
			c.json = true
		}
	}
	wantJSON := c.json
	root := c.root()
	root.SetArgs(normalizeArgs(os.Args[1:]))
	err := root.ExecuteContext(ctx)
	stop()
	if err == nil || errors.Is(err, errStopReview) {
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
	if c.json || wantJSON {
		response := object{"schema_version": 1, "ok": false, "error": object{"code": name, "message": err.Error()}}
		if c.partial != nil {
			response["data"] = c.partial
		}
		var partial *importFailure
		if errors.As(err, &partial) {
			response["data"] = partial.report
			response["error"] = object{"code": "import_failed", "message": err.Error()}
		}
		json.NewEncoder(os.Stdout).Encode(response)
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
func (c *cli) root() *cobra.Command {
	r := &cobra.Command{Use: "dk", Version: dk.Version, Short: "DayKnow 本地知识库", SilenceErrors: true, SilenceUsage: true}
	r.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return store.ErrInvalid
		}
		if c.json || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
			if c.json {
				return c.print(object{"version": dk.Version, "help": cmd.UsageString()})
			}
			return cmd.Help()
		}
		return tui.Run(cmd.Context(), c.options())
	}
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
			cmd.Flags().StringVar(&c.scope, "scope", "", "兼容旧版")
			_ = cmd.Flags().MarkHidden("scope")
		}
		r.AddCommand(cmd)
		return cmd
	}
	r.PersistentFlags().StringArrayVar(&c.spaces, "space", nil, "-space 名称或 Git 路径，跨项目检索时可重复指定")
	r.PersistentFlags().BoolVar(&c.global, "global", false, "全局知识（默认读取）")
	r.PersistentFlags().BoolVar(&c.personal, "personal", false, "仅个人知识")
	r.PersistentPreRunE = c.selectTarget
	r.AddCommand(c.importCommand())
	add("backup DIR", "完整备份到新目录（包含个人知识）", 1, 1, false)
	add("restore BACKUP DIR", "从可信备份恢复到新目录", 2, 2, false)
	add("export DIR", "导出已发布 Markdown 到新目录", 1, 1, true)
	space := add("space [NAME | rename OLD NEW | rm NAME | restore NAME | claim NAME]", "列出、查看或管理空间", 0, 3, false)
	space.Flags().BoolVar(&c.archived, "archived", false, "列出已归档空间")
	add("stats", "查看总览或使用 -space NAME 查看向量化进度", 0, 0, false)
	add("init", "初始化知识库", 0, 0, false)
	add("config [KEY [VALUE]]", "查看或修改本地配置", 0, 2, false)
	add("status", "查看知识库、索引与向量状态", 0, 0, false)
	a := add("add FILE|-", "提交 Markdown 草稿", 1, 1, true)
	a.Flags().StringVar(&c.title, "title", "", "默认取首行")
	c.writing(a)
	newCmd := add("new TITLE", "创建草稿", 1, 1, true)
	edit := add("edit ID", "提交修订稿", 1, 1, true)
	edit.Flags().BoolVar(&c.draft, "draft", false, "修改待审或已驳回的草稿")
	edit.Flags().StringVar(&c.title, "title", "", "修改标题")
	for _, cmd := range []*cobra.Command{newCmd, edit} {
		c.writing(cmd)
		cmd.Flags().StringVar(&c.file, "file", "", "读取文件或 -，默认使用 EDITOR")
	}
	rm := add("rm ID", "移入回收站或恢复", 1, 1, true)
	rm.Flags().BoolVar(&c.restore, "restore", false, "恢复")
	rm.Flags().BoolVar(&c.yes, "yes", false, "指定版本后免确认")
	for _, cmd := range []*cobra.Command{rm, edit} {
		cmd.Flags().StringVar(&c.rev, "revision", "", "预期版本")
	}
	add("review [ID]", "列出草稿或在终端审核指定草稿", 0, 1, true).Flags().BoolVar(&c.batch, "batch", false, "在终端逐篇审核，输入 quit 停止")
	list := add("ls", "列出已发布知识", 0, 0, true)
	list.Flags().BoolVar(&c.stale, "stale", false, "待复核")
	list.Flags().BoolVar(&c.trash, "trash", false, "列出回收站")
	add("show ID", "读取笔记", 1, 1, true).Flags().BoolVar(&c.links, "links", false, "列出引用、反向链接和相关知识")
	auth := add("authorize [ID embed|rerank]", "授权单篇正文或用 -space NAME --embed 授权整个空间", 0, 2, true)
	auth.Flags().BoolVar(&c.embed, "embed", false, "授权空间当前和未来发布的笔记用于向量化")
	auth.Flags().BoolVar(&c.revoke, "revoke", false, "撤销")
	search := add("search QUERY", "全文或混合检索", 1, 1, true)
	search.Flags().BoolVar(&c.hybrid, "hybrid", false, "允许远程向量化本次查询")
	search.Flags().BoolVar(&c.rerank, "rerank", false, "允许重排查询和已授权片段，需 --hybrid")
	search.Flags().IntVar(&c.limit, "limit", 0, "最大结果数")
	mcp := add("mcp", "启动 MCP stdio 服务", 0, 0, false)
	mcp.Flags().BoolVar(&c.hybrid, "allow-hybrid", false, "允许工具显式选择远程查询向量化")
	mcp.Flags().BoolVar(&c.rerank, "allow-rerank", false, "允许工具显式选择远程重排，需 --allow-hybrid")
	con := add("context [QUERY]", "生成带引用的上下文", 0, 1, false)
	con.Flags().BoolVar(&c.usePolicy, "use-policy", false, "本次任务使用 agent.retrieval 配置，可能外发查询和已授权片段")
	con.Flags().BoolVar(&c.hybrid, "hybrid", false, "允许远程向量化本次任务查询")
	con.Flags().BoolVar(&c.rerank, "rerank", false, "允许重排查询与已授权片段，需 --hybrid")
	con.Flags().IntVar(&c.tokens, "tokens", 0, "估算 token 上限")
	con.Flags().StringSliceVar(&c.files, "files", nil, "关联文件优先")
	con.Flags().IntVar(&c.budget, "budget", 0, "最大字符数")
	idx := add("index", "更新检索索引", 0, 0, true)
	idx.Flags().BoolVar(&c.embed, "embed", false, "为已授权正文生成向量")
	idx.Flags().BoolVar(&c.rebuild, "rebuild", false, "重新索引全部可见笔记")
	idx.Flags().IntVar(&c.embedding.Workers, "workers", 2, "并发请求数 1..16")
	idx.Flags().IntVar(&c.embedding.BatchSize, "batch-size", 8, "每次发送的分块数 1..64")
	idx.Flags().IntVar(&c.embedding.Rate, "rate", 4, "每秒最多请求数 1..100")
	idx.Flags().IntVar(&c.embedding.Retries, "retry", 2, "每批重试次数 0..5，使用 --retry=N")
	idx.Flags().Lookup("retry").NoOptDefVal = "2"
	add("doctor", "检查配置和 SQLite FTS5", 0, 0, false).Flags().BoolVar(&c.probe, "remote", false, "向远程嵌入和重排服务发送固定测试文本")
	return r
}

func (c *cli) run(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if cmd.Name() == "backup" || cmd.Name() == "restore" {
		if c.global || len(c.spaces) > 0 {
			return fmt.Errorf("%w: 备份和恢复作用于完整知识库", store.ErrInvalid)
		}
		if cmd.Name() == "backup" {
			if e := store.BackupLibrary(ctx, c.options(), args[0]); e != nil {
				return e
			}
			return c.print(args[0])
		}
		if cmd.Name() == "restore" {
			if cmd.Flags().Changed("home") {
				return store.ErrInvalid
			}
			if e := store.Restore(ctx, args[0], args[1]); e != nil {
				return e
			}
			return c.print(args[1])
		}
	}
	if cmd.Name() == "mcp" {
		return agent.Serve(ctx, c.options(), c.hybrid, c.rerank)
	}
	if cmd.Name() == "config" && (len(c.spaces) > 0 || c.global) {
		return store.ErrInvalid
	}
	s, err := store.Open(ctx, c.options(), cmd.Name() == "init")
	if err != nil {
		if cmd.Name() == "doctor" {
			return fmt.Errorf("检查数据目录、config.yaml 和 index.sqlite，首次使用请运行 dk init: %w", err)
		}
		return err
	}
	defer s.Close()
	var arg string
	if len(args) > 0 {
		arg = args[0]
	}
	var data any
	switch cmd.Name() {
	case "space", "stats":
		return c.spacesCommand(ctx, s, args, cmd.Name() == "stats")
	case "export":
		data, err = s.Export(ctx, c.scope, arg)
	case "init":
		return c.initialized(s)
	case "config":
		return c.settings(ctx, s, args)
	case "status":
		return c.status(ctx, s)
	case "doctor":
		return c.doctor(ctx, s)
	case "authorize":
		if c.embed && len(args) == 0 && len(c.spaces) == 1 {
			return c.authorizeSpace(ctx, s)
		}
		if c.embed || len(args) != 2 {
			return fmt.Errorf("%w: dk authorize ID embed|rerank 或 dk authorize -space NAME --embed", store.ErrInvalid)
		}
		return c.authorize(ctx, s, arg, args[1])
	case "index":
		return c.index(cmd, s)
	case "add", "new", "edit":
		data, err = c.compose(cmd, s, arg)
	case "rm":
		err = c.move(ctx, s, arg)
		data = object{"id": arg, "restored": c.restore}
	case "show":
		if c.links {
			data, err = s.Links(ctx, arg, c.scope)
		} else {
			data, err = s.Get(ctx, arg, c.scope)
		}
	case "ls", "review":
		var notes []store.Note
		if c.trash {
			notes, err = s.Trash(ctx, c.scope)
		} else {
			notes, err = s.List(ctx, c.scope, cmd.Name() == "review")
		}
		if err != nil {
			return err
		}
		if c.batch {
			if len(args) > 0 || c.json {
				return store.ErrInvalid
			}
			return reviewBatch(ctx, s, notes)
		}
		if arg != "" {
			for _, n := range notes {
				if n.ID != arg {
					continue
				}
				if c.json {
					return c.print(n)
				}
				return review(ctx, s, n, bufio.NewReader(os.Stdin))
			}
			return store.ErrNotFound
		}
		for i := range notes {
			notes[i].Content = ""
		}
		if c.stale {
			filtered := notes[:0]
			for _, n := range notes {
				if n.Freshness != "current" {
					filtered = append(filtered, n)
				}
			}
			notes = filtered
		}
		data = notes
	case "search":
		o := store.SearchOptions{Query: arg, Limit: c.limit, Scope: c.scope}
		if c.hybrid {
			result, e := s.Hybrid(ctx, o, c.rerank)
			if e != nil {
				return e
			}
			if c.json {
				return json.NewEncoder(os.Stdout).Encode(object{"schema_version": 1, "ok": true, "mode": result.Mode, "data": result.Items, "warnings": result.Warnings})
			}
			for _, w := range result.Warnings {
				fmt.Fprintln(os.Stderr, w)
			}
			data = result.Items
		} else if c.rerank {
			return store.ErrInvalid
		} else {
			data, err = s.Search(ctx, o)
		}
	case "context":
		data, err = s.BuildContext(ctx, store.ContextOptions{UsePolicy: c.usePolicy, Hybrid: c.hybrid, Rerank: c.rerank, Task: arg, Budget: c.budget, Tokens: c.tokens, Files: c.files})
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
func review(ctx context.Context, s *store.Store, n store.Note, in *bufio.Reader) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("请在交互终端审核")
	}
	if n.Base != "" {
		old, e := s.Get(ctx, n.ID, n.Scope)
		if e == nil {
			fmt.Println("已发布", safe(old.Title), safe(old.Content))
		} else if errors.Is(e, store.ErrConflict) {
			fmt.Println("旧版摘要不匹配，将重新校验版本")
		} else {
			return e
		}
	}
	if n.Reason != "" {
		fmt.Println("已驳回", safe(n.Reason), "请用 edit --draft 修改")
		return nil
	}
	if s.Queued(n) {
		fmt.Printf("发布后将自动向量化至 %q，模型 %q\n", s.Config.Remote.BaseURL, s.Config.Remote.Embedding)
	}
	if n.Source != "" {
		fmt.Printf("导入来源 %q\n", n.Source)
	}
	fmt.Println("草稿", safe(n.Type), safe(strings.Join(n.Tags, ",")), safe(n.Task), safe(n.Commit), safe(strings.Join(n.Files, ",")), safe(n.ReviewAfter), "pin", n.Pinned)
	fmt.Printf("%s [%s] %s\n%s\n\n输入 publish 确认发布，reject 理由 驳回，quit 退出，其他输入跳过 > ", n.ID, safe(n.Location()), safe(n.Title), safe(n.Content))
	line, e := in.ReadString('\n')
	if e != nil {
		return e
	}
	if strings.TrimSpace(line) == "quit" {
		return errStopReview
	}
	if reason, ok := strings.CutPrefix(strings.TrimSpace(line), "reject "); ok {
		return s.Reject(ctx, n, reason)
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
	show := func(n store.Note) {
		fmt.Printf("%s [%s] %s\n", n.ID, safe(n.Location())+"/"+n.Status+"/"+n.Freshness, safe(n.Title))
	}
	switch x := v.(type) {
	case store.Relations:
		for _, group := range []struct {
			label string
			notes []store.Note
		}{{"引用", x.Outgoing}, {"反向链接", x.Backlinks}, {"相关", x.Related}} {
			for _, n := range group.notes {
				fmt.Print(group.label, " ")
				show(n)
			}
		}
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
		for _, w := range x.Warnings {
			fmt.Fprintln(os.Stderr, w)
		}
		fmt.Println(safe(x.Markdown))
	default:
		fmt.Println(x)
	}
	return nil
}
