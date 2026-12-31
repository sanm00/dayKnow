package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
)

// Cobra accepts --space. Also accept the documented single-dash spelling.
func normalizeArgs(args []string) []string {
	out := append([]string(nil), args...)
	for i, a := range out {
		if a == "--" {
			break
		}
		if a == "-space" || strings.HasPrefix(a, "-space=") {
			out[i] = "-" + a
		}
	}
	return out
}

func (c *cli) options() store.Options {
	return store.Options{Home: c.home, Spaces: c.spaces, IncludeDefault: c.def, IncludePersonal: c.personal, AllSpaces: c.global}
}
func (c *cli) selection() string {
	var labels []string
	if c.hub {
		labels = append(labels, c.label("统一知识中心", "hub"))
	} else if c.global {
		labels = append(labels, c.label("全局", "global"))
	} else if c.def || !c.personal && len(c.spaces) == 0 {
		labels = append(labels, c.label("默认", "default"))
	}
	for _, s := range c.spaces {
		labels = append(labels, "-space "+s)
	}
	if c.personal {
		labels = append(labels, c.label("私人", "personal"))
	}
	return safe(strings.Join(labels, " + "))
}
func (c *cli) selectTarget(cmd *cobra.Command, args []string) error {
	name := cmd.Name()
	if (name == "new" || name == "add") && !store.ValidOwner(c.owner) {
		return store.ErrInvalid
	}
	if cmd.Flags().Changed("owner") && name != "new" && name != "add" && c.filter.Owner != "all" && !store.ValidOwner(c.filter.Owner) {
		return store.ErrInvalid
	}
	if (name == "ls" || name == "search") && c.filter.Owner == "" {
		c.filter.Owner = store.OwnerUser
		c.filter.IncludeUnassigned = true
	}
	var spaces []string
	for _, space := range c.spaces {
		switch space {
		case "default":
			c.def = true
		case "space=default":
			spaces = append(spaces, "default")
		default:
			spaces = append(spaces, space)
		}
	}
	c.spaces = spaces
	if c.global && (c.def || len(c.spaces) > 0) {
		return fmt.Errorf("%w: --global 只能与 --personal 组合", store.ErrInvalid)
	}
	count := len(c.spaces)
	if c.def {
		count++
	}
	if c.personal {
		count++
	}
	explicit := count > 0 || c.global
	for key, p := range map[string]float64{"embed-price": c.embedPrice, "rerank-price": c.rerankPrice} {
		if cmd.Flags().Changed(key) && (!c.usage || p <= 0 || math.IsNaN(p) || math.IsInf(p, 0)) {
			return store.ErrInvalid
		}
	}
	if (c.usage || c.cacheStats) && explicit {
		return store.ErrInvalid
	}
	if name == "context" {
		c.filter.Task = c.task
		c.filter.Commit = c.commit
	}
	if c.approveAll && (len(args) > 0 || c.batch || c.json || c.global || count != 1) {
		return fmt.Errorf("%w: --approve-all 需要显式单空间与人工确认", store.ErrInvalid)
	}
	switch name {
	case "auth", "cache", "config", "init", "backup", "restore":
		if explicit {
			return store.ErrInvalid
		}
	case "space":
		if c.global || c.def || len(c.spaces) > 0 || c.personal && (len(args) > 0 || c.archived) {
			return store.ErrInvalid
		}
	case "archive", "unarchive", "delete", "verify", "supersede", "issue", "context", "duplicates", "ls", "search", "show", "dk", "stats", "status", "review", "edit", "history", "rollback":
		if (name == "edit" || name == "archive" || name == "unarchive" || name == "delete" || name == "supersede" || name == "verify" || name == "rollback") && (count > 1 || c.global) {
			return store.ErrInvalid
		}
		if !explicit {
			c.global = true
		}
	case "sync", "export", "index":
	case "mcp":
		if c.hub && explicit {
			return fmt.Errorf("%w: --hub 独立选择空间，不能与其他空间参数一起使用", store.ErrInvalid)
		}
		if c.personal {
			return fmt.Errorf("%w: MCP 不提供个人空间访问", store.ErrInvalid)
		}
		if !explicit && !cmd.Flags().Changed("hub") {
			c.hub = true
		}
		if !c.hub && (c.global || c.def || count != 1) {
			c.readOnly = true
		}
	case "authorize":
		if !explicit || c.global || count != 1 {
			return fmt.Errorf("%w: 请指定一个授权目标", store.ErrInvalid)
		}
	default:
		if count > 1 || c.global {
			return fmt.Errorf("%w: 请指定单一空间", store.ErrInvalid)
		}
	}
	if !c.global && count <= 1 && len(c.spaces) == 0 {
		c.scope = "global"
		if c.personal {
			c.scope = "personal"
		}
	}
	if name == "search" {
		selected := 0
		for _, v := range []bool{c.keyword, c.vector, c.hybrid, c.rerank, c.mode != "", c.usePolicy, c.auto, c.smart} {
			if v {
				selected++
			}
		}
		if selected > 1 || (c.usePolicy || c.auto || c.smart || c.mode == "smart" || c.mode == "auto") && c.exact {
			return fmt.Errorf("%w: 请只选择一种检索模式", store.ErrInvalid)
		}
		// Explicit choices, including strict keyword search, override search.mode.
		// Keep --use-policy (and its explicit false value) for existing scripts.
		if selected == 0 && !c.exact && !cmd.Flags().Changed("use-policy") {
			c.usePolicy = true
		}
		switch c.mode {
		case "", "keyword":
		case "auto":
			c.auto = true
		case "smart":
			c.smart = true
		case "vector":
			c.vector = true
		case "hybrid":
			c.hybrid = true
		case "rerank":
			c.rerank = true
		default:
			return store.ErrInvalid
		}
	}
	if name == "search" && (c.snippet < 1 || c.snippet > 4000 || c.candidates < 2 || c.candidates > 100 || cmd.Flags().Changed("rerank-candidates") && !c.rerank && !c.usePolicy && !c.auto && !c.smart) {
		return store.ErrInvalid
	}
	if name == "search" || name == "context" {
		c.hybrid = c.hybrid || c.rerank
	}
	if c.sortBy != "" && c.sortBy != "updated" && c.sortBy != "title" || c.filter.Lang != "" && c.filter.Lang != "zh" && c.filter.Lang != "en" {
		return store.ErrInvalid
	}
	if c.verbose {
		fmt.Fprintf(cmd.ErrOrStderr(), "dk %s · %s\n", name, c.selection())
		c.explain = true
	}
	if c.offset < 0 || c.limit < 0 || c.limit > 10000 {
		return store.ErrInvalid
	}
	return nil
}
