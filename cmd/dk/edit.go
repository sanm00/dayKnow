package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func (c *cli) writing(cmd *cobra.Command) {
	f := cmd.Flags()
	if cmd.Name() != "edit" {
		f.StringVar(&c.valueAssessment, "value-assessment", "", "Agent 自动新增的复用场景和价值判断（JSON）")
		f.StringVar(&c.owner, "owner", "user", "知识归属 user | agent，默认归用户")
	}
	f.BoolVar(&c.agentWrite, "agent", false, "标记 Agent 提交，按自动化来源审核")
	f.StringVar(&c.kind, "type", "", "知识类型")
	f.StringSliceVar(&c.tags, "tags", nil, "标签")
	f.StringSliceVar(&c.files, "files", nil, "项目相对路径")
	f.StringVar(&c.task, "task", "", "任务编号")
	f.StringVar(&c.commit, "commit", "", "Git commit")
	f.StringVar(&c.date, "review-after", "", "复核日期 YYYY-MM-DD")
	f.BoolVar(&c.pin, "pin", false, "置顶")
}
func (c *cli) compose(cmd *cobra.Command, s *store.Store, arg string) (store.Note, error) {
	ctx := cmd.Context()
	if c.agentWrite && (c.draft || c.personal) {
		return store.Note{}, store.ErrInvalid
	}
	var n store.Note
	var e error
	if cmd.Name() == "edit" {
		if c.draft {
			n, e = s.Draft(ctx, arg, c.scope)
		} else {
			n, e = s.Get(ctx, arg, c.scope)
		}
		if e != nil {
			return n, e
		}
		if c.rev != "" && n.Revision != c.rev {
			return n, store.ErrConflict
		}
	} else {
		n.Scope = c.scope
		n.Owner = c.owner
	}
	if c.agentWrite && n.Scope == "personal" {
		return store.Note{}, store.ErrInvalid
	}
	if c.agentWrite && store.AgentNote(n).Redacted {
		return store.Note{}, store.ErrRedacted
	}
	p := n.Proposal
	if cmd.Flags().Changed("value-assessment") {
		var assessment store.ValueAssessment
		if !c.agentWrite || p.Owner != store.OwnerAgent || json.Unmarshal([]byte(c.valueAssessment), &assessment) != nil {
			return store.Note{}, fmt.Errorf("%w: --value-assessment requires --agent --owner agent and valid assessment JSON", store.ErrInvalid)
		}
		p.ValueAssessment = &assessment
	}
	if cmd.Name() == "new" {
		p.Title = arg
		p.Content = "# " + arg + "\n\n"
	}
	if c.title != "" {
		p.Title = c.title
	}
	f := cmd.Flags()
	if f.Changed("type") {
		p.Type = c.kind
	}
	if f.Changed("tags") {
		p.Tags = c.tags
	}
	if f.Changed("task") {
		p.Task = c.task
	}
	if f.Changed("files") {
		p.Files = c.files
	}
	if f.Changed("commit") {
		p.Commit = c.commit
	}
	if f.Changed("review-after") {
		p.ReviewAfter = c.date
	}
	if f.Changed("pin") {
		p.Pinned = c.pin
	}
	if cmd.Name() == "add" {
		c.file = arg
	}
	var b []byte
	switch c.file {
	case "-":
		b, e = io.ReadAll(os.Stdin)
	case "":
		b, e = editor(ctx, p.Content)
	default:
		b, e = os.ReadFile(c.file)
	}
	if e != nil {
		return n, e
	}
	p.Content = string(b)
	if c.agentWrite {
		if cmd.Name() == "edit" {
			n, e = s.ReviseAgent(ctx, n.ID, n.Revision, p)
		} else if p.Task != "" && (p.Scope == "project" || p.Scope == "") {
			n, e = s.ProposeTask(ctx, p)
		} else {
			n, e = s.ProposeAgent(ctx, p)
		}
	} else if cmd.Name() == "edit" {
		n, e = s.Revise(ctx, n.ID, n.Revision, p, c.draft)
	} else {
		n, e = s.Propose(ctx, p)
	}
	if c.agentWrite {
		n = store.AgentNote(n)
	}
	n.SpaceReason = c.spaceReason
	if cmd.Name() == "edit" {
		n.SpaceReason = "original"
	}
	if n.Scope == "global" {
		n.Space = "default"
	}
	n.Content = ""
	return n, e
}
func editor(ctx context.Context, body string) ([]byte, error) {
	args := strings.Fields(os.Getenv("EDITOR"))
	if len(args) == 0 {
		args = []string{"vi"}
	}
	f, e := os.CreateTemp("", "dk-*.md")
	if e != nil {
		return nil, e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(body)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, args[0], append(args[1:], f.Name())...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		return nil, e
	}
	return os.ReadFile(f.Name())
}
func (c *cli) move(ctx context.Context, s *store.Store, id string) error {
	rev := c.rev
	if c.yes {
		if rev == "" {
			return fmt.Errorf("%w: --yes requires --revision", store.ErrInvalid)
		}
	} else {
		if c.json || !term.IsTerminal(int(os.Stdin.Fd())) {
			return fmt.Errorf("%w: require --yes --revision", store.ErrInvalid)
		}
		notes, e := s.List(ctx, c.scope, false)
		if c.restore {
			notes, e = s.ArchivedNotes(ctx, c.scope)
		}
		if e != nil {
			return e
		}
		var item store.Note
		for _, n := range notes {
			if n.ID == id {
				item = n
			}
		}
		if item.ID == "" {
			return store.ErrNotFound
		}
		if rev != "" && rev != item.Revision {
			return store.ErrConflict
		}
		rev = item.Revision
		action := "归档"
		if c.restore {
			action = "恢复"
		}
		fmt.Fprintf(os.Stderr, "%s %s [%s]？输入 yes 确认 > ", action, safe(item.Title), item.ID)
		answer, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil {
			return e
		}
		if strings.TrimSpace(answer) != "yes" {
			return fmt.Errorf("已取消")
		}
	}
	return s.Move(ctx, id, c.scope, rev, c.restore)
}

func (c *cli) authorize(ctx context.Context, s *store.Store, id, purpose string) error {
	if c.json || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return store.ErrInvalid
	}
	n, e := s.Get(ctx, id, c.scope)
	if e != nil {
		return e
	}
	r := s.Config.Remote
	model := r.Embedding
	if purpose == "rerank" {
		model = r.Rerank
	}
	action := "authorize"
	if c.revoke {
		action = "revoke"
	}
	fmt.Printf("%q %q %q\n%s\n%s\n输入 %s 确认 > ", r.BaseURL, model, purpose, n.Revision, safe(n.Content), action)
	line, e := bufio.NewReader(os.Stdin).ReadString('\n')
	if e != nil {
		return e
	}
	if strings.TrimSpace(line) != action {
		return fmt.Errorf("已取消")
	}
	return s.Authorize(ctx, n, purpose, c.revoke)
}

func (c *cli) authorizeSpace(ctx context.Context, s *store.Store, purpose string) error {
	if c.json || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("%w: 请在交互终端确认空间授权", store.ErrInvalid)
	}
	r := s.Config.Remote
	if !c.revoke && !r.Enabled {
		return fmt.Errorf("%w: 请先启用 remote.enabled", store.ErrInvalid)
	}
	model := r.Embedding
	if purpose == "rerank" {
		model = r.Rerank
	}
	fmt.Printf("空间 %q · 服务 %q · 模型 %q · 用途 %s\n", c.spaces[0], r.BaseURL, model, purpose)
	action := "authorize"
	if c.revoke {
		action = "revoke"
		fmt.Println("撤销此用途的空间授权。撤销向量化会清除本空间向量缓存。独立单篇授权仍有效，无法收回已发送的数据。")
	} else if purpose == "rerank" {
		fmt.Println("允许将此空间全部现有和未来发布的候选片段发送至该服务重排。单篇排除仍生效。不授予向量化权限。")
	} else {
		fmt.Println("允许此空间现有和未来发布的正文发送到该服务生成向量，可能计费。smart/auto 会自动处理新发布内容，包括 Agent 写入和同步。单篇排除和敏感保护仍生效，检测可能漏报。不授予重排权限。")
	}
	fmt.Printf("输入 %s 确认 > ", action)
	line, e := bufio.NewReader(os.Stdin).ReadString('\n')
	if e != nil {
		return e
	}
	if strings.TrimSpace(line) != action {
		return fmt.Errorf("已取消")
	}
	return s.SetSpaceGrant(ctx, purpose, c.revoke)
}
