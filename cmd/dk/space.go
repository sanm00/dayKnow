package main

import (
	"fmt"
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
	return store.Options{Home: c.home, Spaces: c.spaces, IncludeGlobal: c.global}
}

func (c *cli) selectTarget(cmd *cobra.Command, _ []string) error {
	if c.scope != "" {
		if c.global || c.personal {
			return store.ErrInvalid
		}
		switch c.scope {
		case "project":
			if len(c.spaces) == 0 {
				return fmt.Errorf("%w: 请用 -space 名称 指定项目", store.ErrInvalid)
			}
		case "global":
			c.global = true
		case "personal":
			c.personal = true
		default:
			return store.ErrInvalid
		}
		c.scope = ""
	}
	if c.personal {
		if c.global || len(c.spaces) > 0 || cmd.Flags().Lookup("scope") == nil {
			return fmt.Errorf("%w: --personal 只能单独用于支持个人知识的命令", store.ErrInvalid)
		}
		c.scope = "personal"
	}
	if len(c.spaces) > 1 || len(c.spaces) > 0 && c.global {
		switch cmd.Name() {
		case "search", "ls", "context", "show", "mcp":
		default:
			return fmt.Errorf("%w: 该命令只接受一个目标", store.ErrInvalid)
		}
	}
	if len(c.spaces) == 0 {
		if c.global {
			c.scope = "global"
		}
		switch cmd.Name() {
		case "new", "add", "import":
			if c.scope == "" {
				return fmt.Errorf("%w: 请指定 -space 名称、--global 或 --personal", store.ErrInvalid)
			}
		case "mcp":
			if !c.global {
				return fmt.Errorf("%w: 请指定 -space 名称 或 --global", store.ErrInvalid)
			}
		}
	}
	return nil
}
