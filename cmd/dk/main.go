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
	valueAssessment                                    string
	issueKind, reason, nextRevision                    string
	undo                                               bool
	hub, noSpaceManagement                             bool
	auto, smart, cache, cacheStats                     bool
	embedPrice, rerankPrice                            float64
	quiet, verbose, noColor, highlight, plain, english bool
	statsTags, statsTypes, statsVectors, usage         bool
	format                                             string
	filter                                             store.NoteFilter
	projectOnly                                        bool
	owner, spaceReason                                 string
	sortBy                                             string
	dryRun                                             bool
	snippet, candidates                                int
	explain                                            bool
	approveAll                                         bool
	noTypo, exact                                      bool
	def, readOnly, raw, meta, fullID, keyword, vector  bool
	mode                                               string
	offset                                             int
	probe, usePolicy                                   bool
	embedding                                          store.EmbedOptions
	partial                                            *store.EmbedReport
	rechecks                                           bool
	archived, batch, links                             bool
	tokens                                             int
	stale                                              bool
	hybrid, rerank, embed, revoke                      bool
	rev, file, task, commit, date                      string
	pin, draft, yes, restore, agentWrite               bool
	tags, files                                        []string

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
	case errors.Is(err, store.ErrSpaceRequired):
		code, name = 2, "space_required"
	case errors.Is(err, store.ErrArchiveRequired):
		code, name = 4, "archive_required"
	case errors.Is(err, store.ErrInvalid):
		code, name = 2, "invalid_input"
	case errors.Is(err, store.ErrNotFound):
		code, name = 3, "not_found"
	case errors.Is(err, store.ErrConflict):
		code, name = 4, "conflict"
	}
	if c.json || wantJSON {
		response := object{"schema_version": 2, "ok": false, "error": object{"code": name, "message": err.Error()}}
		if c.partial != nil {
			response["data"] = c.partial
		}
		var syncFailure *syncError
		if errors.As(err, &syncFailure) {
			response["data"] = syncFailure.reports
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
		return tui.Run(cmd.Context(), c.options(), c.noColor, editor)
	}
	r.PersistentFlags().BoolVar(&c.quiet, "quiet", false, "精简列表和搜索，关闭进度提示")
	r.PersistentFlags().BoolVar(&c.verbose, "verbose", false, "在标准错误输出命令与范围")
	r.PersistentFlags().BoolVar(&c.noColor, "no-color", false, "禁用颜色和终端样式")
	r.MarkFlagsMutuallyExclusive("quiet", "verbose")
	r.PersistentFlags().StringVar(&c.home, "home", os.Getenv("DAYKNOW_HOME"), "知识库目录（默认 ~/.dayknow）")
	r.PersistentFlags().BoolVar(&c.json, "json", false, "结构化输出")
	r.SetFlagErrorFunc(func(_ *cobra.Command, e error) error { return fmt.Errorf("%w: %v", store.ErrInvalid, e) })
	add := func(use, help string, min, max int) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: help, Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < min || len(args) > max {
				return fmt.Errorf("%w: dk %s", store.ErrInvalid, use)
			}
			return nil
		}, RunE: c.run}
		r.AddCommand(cmd)
		return cmd
	}
	r.PersistentFlags().StringArrayVarP(&c.spaces, "space", "s", nil, "-space 名称或 Git 路径，跨项目检索时可重复指定")
	r.PersistentFlags().BoolVar(&c.def, "default", false, "默认知识空间")
	r.PersistentFlags().BoolVar(&c.global, "global", false, "默认库和全部活动命名空间，不含私人知识")
	r.PersistentFlags().BoolVar(&c.personal, "personal", false, "显式加入私人知识")
	r.PersistentPreRunE = c.selectTarget
	r.AddCommand(c.importCommand())
	login := add("auth login|status|logout", "管理本库的远程 API Key（登录、状态、退出）", 1, 1)
	login.Flags().Bool("stdin", false, "仅 login 从非终端标准输入读取单行密钥")
	login.SetFlagErrorFunc(func(*cobra.Command, error) error { return store.ErrInvalid })
	retired := add("rm", "已停用，请用 archive 或 unarchive", 0, 1)
	retired.Hidden = true
	retired.RunE = func(*cobra.Command, []string) error {
		return fmt.Errorf("%w: use dk archive ID or dk unarchive ID", store.ErrInvalid)
	}
	syncCmd := add("sync", "从已保存的来源增量导入草稿", 0, 0)
	syncCmd.Flags().BoolVar(&c.dryRun, "dry-run", false, "只预览来源和变更")
	add("duplicates", "查找已发布正文完全相同的笔记", 0, 0)
	add("backup DIR", "完整备份到新目录（包含个人知识）", 1, 1)
	add("restore BACKUP DIR", "从可信备份恢复到新目录", 2, 2)
	ex := add("export DIR", "导出已发布内容到新目录", 1, 1)
	ex.Flags().StringVar(&c.format, "format", "markdown", "markdown | json")
	ex.Flags().StringSliceVar(&c.filter.Tags, "tags", nil, "包含所有指定标签")
	ex.Flags().BoolVar(&c.dryRun, "dry-run", false, "只统计导出篇数")
	space := add("space [NAME | create NAME | rename OLD NEW | archive NAME | unarchive NAME | claim NAME | bind NAME | unbind | repo remember | repo forget | migrate common]", "列出、查看或管理空间", 0, 3)
	space.Flags().BoolVar(&c.dryRun, "dry-run", false, "仅核验空 common 空间迁移条件")
	space.Flags().BoolVar(&c.archived, "archived", false, "列出已归档空间")
	stats := add("stats", "查看总览或指定统计项", 0, 0)
	stats.Flags().BoolVar(&c.statsTags, "tags", false, "按标签统计")
	stats.Flags().BoolVar(&c.statsTypes, "types", false, "按类型统计")
	stats.Flags().BoolVar(&c.statsVectors, "vectors", false, "汇总向量化进度")
	stats.Flags().BoolVar(&c.usage, "usage", false, "整个知识库的远程请求与 token 计数，不接受空间参数")
	stats.Flags().BoolVar(&c.cacheStats, "cache", false, "全库查询向量缓存命中率")
	stats.Flags().Float64Var(&c.embedPrice, "embed-price", 0, "嵌入每百万 token 价格，用于 --usage")
	stats.Flags().Float64Var(&c.rerankPrice, "rerank-price", 0, "重排每百万 token 价格，用于 --usage")
	stats.MarkFlagsMutuallyExclusive("tags", "types", "vectors", "usage", "cache")
	add("cache clear", "清除本库全部查询向量和命中计数", 1, 1)
	add("init", "初始化知识库", 0, 0)
	add("config [KEY [VALUE]]", "查看或修改本地配置", 0, 2)
	add("status", "查看知识库、索引与向量状态", 0, 0).Flags().BoolVar(&c.projectOnly, "project", false, "仅显示项目匹配和 MCP 选择值")
	a := add("add FILE|-", "按审核策略写入 Markdown", 1, 1)
	a.Flags().StringVar(&c.title, "title", "", "默认取首行")
	c.writing(a)
	newCmd := add("new TITLE", "按审核策略创建笔记", 1, 1)
	newCmd.Aliases = []string{"create"}
	edit := add("edit ID", "按审核策略提交修订", 1, 1)
	edit.Flags().BoolVar(&c.draft, "draft", false, "修改待审或已驳回的草稿")
	edit.Flags().StringVar(&c.title, "title", "", "修改标题")
	for _, cmd := range []*cobra.Command{newCmd, edit} {
		c.writing(cmd)
		cmd.Flags().StringVar(&c.file, "file", "", "读取文件或 -，默认使用 EDITOR")
	}
	add("history ID", "查看当前版本和历史修订", 1, 1).Flags().BoolVar(&c.rechecks, "rechecks", false, "查看已发布复核及暂缓原因")
	rollback := add("rollback ID REV", "按审核策略将历史版本提交为新修订，需 --revision 当前版本", 2, 2)
	archive := add("archive ID", "归档文档并撤销外发授权", 1, 1)
	unarchive := add("unarchive ID", "取消归档，保留原 ID", 1, 1)
	for _, a := range []*cobra.Command{archive, unarchive} {
		a.Flags().BoolVar(&c.yes, "yes", false, "指定完整 ID 和修订后免确认")
	}
	del := add("delete ID", "永久删除已归档文档，仅限人工确认", 1, 1)
	del.Flags().BoolVar(&c.dryRun, "dry-run", false, "仅预览删除影响")
	replace := add("supersede OLD [NEW]", "用 NEW 替代同空间的 OLD，或 --undo 撤销", 1, 2)
	replace.Flags().BoolVar(&c.undo, "undo", false, "撤销指定旧文档的替代关系")
	replace.Flags().StringVar(&c.nextRevision, "new-revision", "", "预期新文档修订")
	issue := add("issue list", "列出已发布知识的有效性问题", 1, 1)
	issue.Flags().StringVar(&c.issueKind, "kind", "", "due | unknown | changed | missing | source_changed | superseded | conflict")
	verify := add("verify ID", "记录复核依据和下一次复核日期", 1, 1)
	verify.Flags().StringVar(&c.date, "review-after", "", "下次复核日期 YYYY-MM-DD")
	verify.Flags().StringVar(&c.reason, "reason", "", "复核依据")
	for _, cmd := range []*cobra.Command{archive, unarchive, del, replace, verify, edit, rollback} {
		cmd.Flags().StringVar(&c.rev, "revision", "", "预期版本")
	}
	reviewCmd := add("review [ID]", "列出草稿或在终端审核指定草稿", 0, 1)
	reviewCmd.Flags().BoolVar(&c.approveAll, "approve-all", false, "人工确认发布单空间内未修改的 CLI 文件导入草稿")
	reviewCmd.Flags().BoolVar(&c.batch, "batch", false, "在终端逐篇审核，输入 quit 停止")
	list := add("ls", "列出已发布知识", 0, 0)
	list.Aliases = []string{"list"}
	list.Flags().StringVar(&c.sortBy, "sort", "", "updated | title")
	list.Flags().BoolVar(&c.draft, "draft", false, "列出草稿")
	list.Flags().IntVar(&c.limit, "limit", 0, "最多显示数量")
	list.Flags().IntVar(&c.offset, "offset", 0, "跳过记录数")
	list.Flags().BoolVar(&c.fullID, "full-id", false, "完整 ID")

	list.Flags().BoolVar(&c.stale, "stale", false, "待复核")
	list.Flags().BoolVar(&c.archived, "archived", false, "列出已归档文档")
	list.MarkFlagsMutuallyExclusive("draft", "stale", "archived")
	show := add("show ID", "读取笔记", 1, 1)
	show.Flags().BoolVar(&c.archived, "archived", false, "查看已归档文档")

	show.Flags().BoolVar(&c.raw, "raw", false, "原始 Markdown")
	show.Flags().BoolVar(&c.meta, "meta", false, "仅元数据")
	show.Flags().BoolVar(&c.draft, "draft", false, "查看草稿")
	show.Flags().BoolVar(&c.links, "links", false, "列出引用、反向链接和相关知识")
	show.MarkFlagsMutuallyExclusive("archived", "draft", "links")
	show.MarkFlagsMutuallyExclusive("draft", "raw", "meta", "links")
	auth := add("authorize [ID]", "交互授权单篇或命名空间", 0, 1)
	auth.Flags().BoolVar(&c.rerank, "rerank", false, "授权单篇或命名空间重排")
	auth.Flags().BoolVar(&c.embed, "embed", false, "授权空间当前和未来发布的笔记用于向量化")
	auth.Flags().BoolVar(&c.revoke, "revoke", false, "撤销")
	search := add("search QUERY", "全文或混合检索", 1, 1)
	for _, cmd := range []*cobra.Command{list, search} {
		f := cmd.Flags()
		f.StringSliceVar(&c.filter.Tags, "tags", nil, "包含所有指定标签")
		f.StringVar(&c.filter.Type, "type", "", "知识类型")
		f.StringVar(&c.filter.Commit, "commit", "", "关联提交前缀")
		f.StringVar(&c.filter.Task, "task", "", "任务 ID")
		f.StringSliceVar(&c.filter.Files, "files", nil, "包含任一关联文件")
		f.StringVar(&c.filter.Lang, "lang", "", "zh | en（根据标题和正文估计）")
	}
	search.Flags().BoolVar(&c.smart, "smart", false, "优先本地检索，必要时允许外发查询及已授权的重排片段")
	search.Flags().BoolVar(&c.auto, "auto", false, "允许远程向量查询，必要时重排已授权片段")
	search.Flags().BoolVar(&c.cache, "cache", false, "复用并保存查询向量 24 小时，需远程检索模式")
	search.Flags().BoolVar(&c.usePolicy, "use-policy", false, "兼容旧命令，默认按 search.mode 检索，可能外发查询及已授权片段")
	search.Flags().IntVar(&c.offset, "offset", 0, "跳过前 N 篇")
	search.Flags().BoolVar(&c.filter.Stale, "stale", false, "仅待复核")
	search.Flags().IntVar(&c.snippet, "snippet", 240, "摘要字符上限 1..4000")
	search.Flags().IntVar(&c.candidates, "rerank-candidates", 20, "重排候选数 2..100")
	search.Flags().BoolVar(&c.explain, "explain", false, "显示请求模式、实际模式和降级")
	search.Flags().BoolVar(&c.noTypo, "no-typo", false, "禁用本地拼写纠正")
	search.Flags().BoolVar(&c.exact, "exact", false, "严格关键词，禁用宽松匹配")
	search.Flags().StringVar(&c.mode, "mode", "", "keyword | vector | hybrid | rerank | auto | smart")
	search.Flags().BoolVar(&c.keyword, "keyword", false, "本次仅本地检索，覆盖 search.mode")
	search.Flags().BoolVar(&c.vector, "vector", false, "远程向量化查询并检索")
	search.Flags().BoolVar(&c.fullID, "full-id", false, "完整 ID")
	search.Flags().BoolVar(&c.hybrid, "hybrid", false, "允许远程向量化本次查询")
	search.Flags().BoolVar(&c.rerank, "rerank", false, "允许重排查询和已授权片段，包含混合检索")
	search.Flags().IntVar(&c.limit, "limit", 0, "最大结果数")
	mcp := add("mcp", "启动 MCP stdio 服务", 0, 0)
	mcp.Long = "由 MCP 客户端通过 stdio 启动。默认访问默认库和全部活动命名空间，可提交知识并管理命名空间。排除个人空间。用 --space 指定已有项目，或 --default 限定默认库只读。"
	mcp.Example = "  dk mcp\n  dk mcp --no-space-management\n  dk mcp --read-only\n  dk mcp --space dayknow"
	// Shadow the inherited CLI-only flag so it cannot be advertised by MCP.
	mcp.Flags().BoolVar(&c.personal, "personal", false, "MCP 禁止个人空间")
	_ = mcp.Flags().MarkHidden("personal")
	mcp.Flags().BoolVar(&c.hub, "hub", false, "显式使用默认的统一知识中心模式，与空间选择参数互斥")
	mcp.Flags().BoolVar(&c.noSpaceManagement, "no-space-management", false, "禁用空间创建、改名、归档与恢复，保留知识提交")
	mcp.Flags().BoolVar(&c.readOnly, "read-only", false, "仅开放读取工具")
	mcp.Flags().BoolVar(&c.hybrid, "allow-hybrid", false, "允许工具显式选择远程查询向量化")
	mcp.Flags().BoolVar(&c.rerank, "allow-rerank", false, "允许工具显式选择远程重排，需 --allow-hybrid")
	con := add("context [QUERY]", "生成带引用的上下文", 0, 1)
	for _, cmd := range []*cobra.Command{con, list, search} {
		cmd.Flags().StringVar(&c.filter.Owner, "owner", "", "知识归属 user | agent | all")
	}
	con.Flags().BoolVar(&c.filter.CurrentOnly, "current-only", false, "只返回当前可引用知识，跳过历史参考")
	con.Flags().BoolVar(&c.usePolicy, "use-policy", false, "本次任务使用 agent.retrieval 配置，可能外发查询和已授权片段")
	con.Flags().BoolVar(&c.hybrid, "hybrid", false, "允许远程向量化本次任务查询")
	con.Flags().BoolVar(&c.rerank, "rerank", false, "允许重排查询与已授权片段，需 --hybrid")
	con.Flags().StringVar(&c.task, "task", "", "筛选关联任务")
	con.Flags().StringVar(&c.commit, "commit", "", "筛选关联提交前缀")
	con.Flags().IntVar(&c.limit, "limit", 0, "引用篇数上限")
	con.Flags().IntVar(&c.tokens, "tokens", 0, "估算 token 上限")
	con.Flags().StringSliceVar(&c.files, "files", nil, "关联文件优先")
	con.Flags().IntVar(&c.budget, "budget", 0, "最大字符数")
	idx := add("index", "更新检索索引", 0, 0)
	idx.Flags().BoolVar(&c.embedding.FailedOnly, "failed", false, "仅重试之前失败的授权分块，需 --embed")
	idx.Flags().BoolVar(&c.dryRun, "dry-run", false, "预览当前范围，不修改索引或调用模型")
	idx.Flags().BoolVar(&c.embed, "embed", false, "为已授权正文生成向量")
	idx.Flags().BoolVar(&c.rebuild, "rebuild", false, "重新索引全部可见笔记")
	idx.Flags().IntVar(&c.embedding.Workers, "workers", 2, "并发请求数 1..16")
	idx.Flags().IntVar(&c.embedding.BatchSize, "batch-size", 8, "每次发送的分块数 1..64")
	idx.Flags().IntVar(&c.embedding.Rate, "rate", 4, "每秒最多请求数 1..100")
	idx.Flags().IntVar(&c.embedding.Retries, "retry", 2, "每批重试次数 0..5，使用 --retry=N")
	idx.Flags().Lookup("retry").NoOptDefVal = "2"
	add("doctor", "检查配置和 SQLite FTS5", 0, 0).Flags().BoolVar(&c.probe, "remote", false, "向远程嵌入和重排服务发送固定测试文本")
	return r
}

func (c *cli) run(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if c.projectOnly {
		p, err := store.ProjectStatus(ctx, c.home)
		if err != nil {
			return err
		}
		if c.json {
			return c.print(object{"key": p.Key, "status": p.Status, "selector": p.Selector, "revision": p.Revision})
		}
		fmt.Printf("%s %q %s\n", p.Status, p.Selector, p.Key)
		return nil
	}
	if cmd.Name() == "sync" {
		return c.syncFiles(ctx)
	}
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
		return agent.Serve(ctx, c.options(), agent.Permissions{Hub: c.hub, NoSpaceManagement: c.noSpaceManagement, AllowHybrid: c.hybrid, AllowRerank: c.rerank, ReadOnly: c.readOnly})
	}
	if cmd.Name() == "config" && (len(c.spaces) > 0 || c.global) {
		return store.ErrInvalid
	}
	opts := c.options()
	if (cmd.Name() == "new" || cmd.Name() == "add") && len(c.spaces) > 0 {
		opts.RequireRegistered = true
	}
	s, err := store.Open(ctx, opts, cmd.Name() == "init")
	if err != nil {
		if cmd.Name() == "doctor" {
			return fmt.Errorf("检查数据目录、config.yaml 和 index.sqlite，首次使用请运行 dk init: %w", err)
		}
		return err
	}
	defer s.Close()
	if cmd.Name() == "new" || cmd.Name() == "add" {
		c.spaceReason = "explicit"
		if !c.def && !c.personal && len(c.spaces) == 0 {
			if cmd.Name() == "add" && args[0] == "-" {
				c.file = "-"
			}
			s, err = c.projectTarget(ctx, s)
			if err != nil {
				return err
			}
		}
	}
	ctx = s.TrackUsage(ctx)
	cmd.SetContext(ctx)
	c.fullID = c.fullID || !s.Config.Display.ShortID
	c.noColor = c.noColor || s.Config.Display.Color == "never" || os.Getenv("NO_COLOR") != "" || !term.IsTerminal(int(os.Stdout.Fd()))
	c.plain = !s.Config.Display.Markdown
	c.english = s.Config.Display.Language == "en"
	if cmd.Name() == "search" {
		cfg := s.Config.Search
		if !cmd.Flags().Changed("snippet") {
			c.snippet = cfg.SnippetLength
		}
		if !cmd.Flags().Changed("rerank-candidates") {
			c.candidates = cfg.Candidates
		}
		if !cmd.Flags().Changed("no-typo") {
			c.noTypo = !cfg.Typo
		}
		c.highlight = cfg.Highlight && !c.noColor
		if c.usePolicy {
			c.auto = cfg.Mode == "auto"
			c.smart = cfg.Mode == "smart"
			c.rerank = cfg.Mode == "rerank"
			c.hybrid = c.rerank || cfg.Mode == "hybrid"
			c.vector = cfg.Mode == "vector"
			if cmd.Flags().Changed("rerank-candidates") && !c.rerank && !c.smart && !c.auto {
				return store.ErrInvalid
			}
		}
	}

	var arg string
	if len(args) > 0 {
		arg = args[0]
	}
	switch cmd.Name() {
	case "archive", "unarchive", "delete", "supersede", "verify", "show", "edit", "review", "authorize", "history", "rollback":
		if arg != "" {
			if c.yes && len(arg) != 32 {
				return store.ErrInvalid
			}
			c.restore = cmd.Name() == "unarchive"
			n, e := s.ResolveID(ctx, arg, c.draft || cmd.Name() == "review", c.restore || c.archived || cmd.Name() == "delete")
			if cmd.Name() == "delete" && errors.Is(e, store.ErrNotFound) {
				if _, active := s.ResolveID(ctx, arg, false, false); active == nil {
					return store.ErrArchiveRequired
				}
			}
			if e != nil {
				return e
			}
			arg = n.ID
			if !c.links {
				s, e = s.Owner(n)
				if e != nil {
					return e
				}
				c.scope = n.Scope
			}
		}
	}
	var data any
	switch cmd.Name() {
	case "cache":
		if arg != "clear" {
			return store.ErrInvalid
		}
		if e := s.ClearQueries(ctx); e != nil {
			return e
		}
		return c.print("已清除查询缓存与命中计数")
	case "duplicates":
		return c.duplicates(ctx, s)
	case "space", "stats":
		if c.statsTypes || c.statsTags || c.statsVectors || c.usage || c.cacheStats {
			return c.statistics(ctx, s)
		}
		return c.spacesCommand(ctx, s, args, cmd.Name() == "stats")
	case "export":
		data, err = s.ExportSelected(ctx, c.scope, arg, c.format, c.filter, c.dryRun)
	case "init":
		return c.initialized(s)
	case "auth":
		return c.auth(cmd, s, arg)
	case "config":
		return c.settings(ctx, s, args)
	case "status":
		return c.status(ctx, s)
	case "doctor":
		return c.doctor(ctx, s)
	case "authorize":
		if !c.embed && !c.rerank {
			if c.revoke || arg != "" || len(c.spaces) != 1 {
				return store.ErrInvalid
			}
			return c.spacesCommand(ctx, s, nil, true)
		}
		if arg == "" && len(c.spaces) != 1 {
			return store.ErrInvalid
		}
		for _, purpose := range []string{"embed", "rerank"} {
			if purpose == "embed" && !c.embed || purpose == "rerank" && !c.rerank {
				continue
			}
			if arg == "" {
				err = c.authorizeSpace(ctx, s, purpose)
			} else {
				err = c.authorize(ctx, s, arg, purpose)
			}
			if err != nil {
				return err
			}
		}
		return nil
	case "index":
		return c.index(cmd, s)
	case "history":
		if c.rechecks {
			records, err := s.ReviewHistory(ctx, arg, c.scope)
			if err != nil {
				return err
			}
			if c.json {
				return c.print(records)
			}
			for _, r := range records {
				fmt.Printf("%s  %s  %s  %s\n", r.At, r.Result, r.Revision, safe(r.Reason))
			}
			return nil
		}
		current, e := s.Get(ctx, arg, c.scope)
		if e != nil {
			return e
		}
		previous, e := s.History(ctx, arg, c.scope)
		if e != nil {
			return e
		}
		current.Content = ""
		versions := append([]store.Note{current}, previous...)
		if c.json {
			return c.print(versions)
		}
		for _, n := range versions {
			fmt.Printf("%s  %s  %s  %s\n", n.Revision, n.Updated, safe(n.Status), safe(n.Title))
		}
		return nil
	case "rollback":
		if c.rev == "" {
			return fmt.Errorf("%w: rollback requires --revision CURRENT", store.ErrInvalid)
		}
		var n store.Note
		n, err = s.Rollback(ctx, arg, c.scope, c.rev, args[1])
		n.Content = ""
		data = n
	case "add", "new", "edit":
		data, err = c.compose(cmd, s, arg)
	case "archive", "unarchive":
		err = c.move(ctx, s, arg)
		if err == nil && !c.json {
			fmt.Printf("%s %s\n", cmd.Name(), arg)
			return nil
		}
		data = object{"id": arg, "action": cmd.Name(), "archived": !c.restore}
	case "delete":
		return c.deleteDocument(ctx, s, arg)
	case "verify", "supersede":
		return c.maintain(ctx, s, cmd.Name(), arg, args)
	case "issue":
		if arg != "list" {
			return store.ErrInvalid
		}
		return c.issues(ctx, s)
	case "show":
		if c.links {
			data, err = s.Links(ctx, arg, c.scope)
		} else {
			var n store.Note
			if c.archived {
				n, err = s.ResolveID(ctx, arg, false, true)
			} else if c.draft {
				n, err = s.Draft(ctx, arg, c.scope)
			} else {
				n, err = s.Get(ctx, arg, c.scope)
			}
			if err != nil {
				return err
			}
			return c.showNote(n)
		}
	case "ls", "review":
		var notes []store.Note
		if c.archived {
			notes, err = s.ArchivedNotes(ctx, c.scope)
		} else {
			notes, err = s.List(ctx, c.scope, cmd.Name() == "review" || c.draft)
		}
		if err != nil {
			return err
		}
		if c.approveAll {
			return approveImports(ctx, s, notes)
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
		if cmd.Name() == "ls" {
			notes = c.filter.Select(notes)
			sortNotes(notes, c.sortBy)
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
		if cmd.Name() == "ls" {
			notes = notes[min(c.offset, len(notes)):]
			if c.limit > 0 {
				notes = notes[:min(c.limit, len(notes))]
			}
		}
		if !c.json && !c.quiet {
			fmt.Printf("范围  %s · 显示 %d 篇\n", c.selection(), len(notes))
			if len(notes) == 0 {
				fmt.Println("没有匹配的知识。可用 dk space 查看空间。")
				if cmd.Name() == "ls" && !c.draft && !c.archived {
					if rows, e := s.SelectedInventory(ctx); e == nil {
						count := 0
						for _, row := range rows {
							count += row.Drafts
						}
						if count > 0 {
							fmt.Printf("该范围有 %d 篇草稿，请用 dk review 并指定相同范围查看。\n", count)
						}
					}
				}
			}
		}
		data = notes
	case "search":
		return c.searchNotes(ctx, s, arg)
	case "context":
		data, err = s.AgentView().BuildContext(ctx, store.ContextOptions{Limit: c.limit, Filter: c.filter, UsePolicy: c.usePolicy, Hybrid: c.hybrid, Rerank: c.rerank, Task: arg, Budget: c.budget, Tokens: c.tokens, Files: c.files})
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
	one, err := s.Owner(n)
	if err != nil {
		return err
	}
	s = one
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
	if s.WillEmbed(n) {
		fmt.Printf("发布后将自动向量化至 %q，模型 %q\n", s.Config.Remote.BaseURL, s.Config.Remote.Embedding)
	}
	if n.Source != "" {
		fmt.Printf("导入来源 %q\n", n.Source)
	}
	fmt.Println("审批原因", safe(n.ReviewReason))
	if n.RecheckReason != "" {
		fmt.Println("复核依据", safe(n.RecheckReason))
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
		if err := s.Reject(ctx, n, reason); err != nil {
			return err
		}
		fmt.Println("已驳回，需修改后重新送审", n.ID)
		return nil
	}
	if strings.TrimSpace(line) != "publish" {
		fmt.Println("已保留草稿，仍需人工审批")
		return nil
	}
	if e = s.Approve(ctx, n); e != nil {
		return e
	}
	fmt.Println("已发布，无需再次审批", n.ID)
	return nil
}
func (c *cli) print(v any) error {
	if c.json {
		return json.NewEncoder(os.Stdout).Encode(object{"schema_version": 2, "ok": true, "data": v, "warnings": []string{}})
	}
	show := func(n store.Note) {
		defer printIssues(n)
		fmt.Printf("%s  %-14s  %s  %s\n", c.noteID(n), safe(location(n))+" · "+ownerLabel(n), safe(n.Title), c.receiptLabel(n.Status, &n.ReviewInfo))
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
		switch x.Action {
		case "skipped":
			fmt.Println(c.label("跳过自动保存，未写入笔记或草稿。", "Automatic save skipped. No note or draft written."), safe(x.SkipReason))
			return nil
		case "duplicate":
			fmt.Println(c.label("重复提交，沿用已有版本。", "Duplicate submission, existing revision retained."))
		case "updated":
			fmt.Println(c.label("已提交原笔记的修订。", "Submitted a revision of the existing note."))
		}
		show(x)
		c.reviewHint(x)
		if x.Content != "" {
			fmt.Println(safe(x.Content))
		}
	case []store.Hit:
		for _, h := range x {
			show(h.Note)
			fmt.Println(safe(h.Snippet))
		}
	case store.ContextResult:
		if len(x.Excluded) > 0 {
			fmt.Fprintf(os.Stderr, "范围内排除的风险项 %v，运行 dk issue list 查看\n", x.Excluded)
		}
		for _, w := range x.Warnings {
			fmt.Fprintln(os.Stderr, w)
		}
		for _, ref := range x.ReferenceCandidates {
			fmt.Fprintf(os.Stderr, "待复核，仅供参考 [%s %s · %s] %s\n%s\n", safe(ref.Source), ref.ID, strings.Join(ref.Issues, ", "), safe(ref.Title), safe(ref.Snippet))
		}
		fmt.Println(safe(x.Markdown))
	default:
		fmt.Println(x)
	}
	return nil
}
