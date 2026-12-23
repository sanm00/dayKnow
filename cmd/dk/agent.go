package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/sanm00/dayKnow/internal/agentsetup"
	"github.com/sanm00/dayKnow/internal/project"
	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
)

type agentReport struct {
	Home         string              `json:"home,omitempty"`
	Space        string              `json:"space,omitempty"`
	Review       string              `json:"review_mode,omitempty"`
	ReadOnly     bool                `json:"read_only"`
	Server       string              `json:"server"`
	ClientAccess string              `json:"client_access"`
	Clients      []agentsetup.Result `json:"clients"`
}
type agentFailure struct{ report agentReport }

func (*agentFailure) Error() string {
	return "Agent 接入未完成，请检查逐项结果 / Agent setup incomplete, check client results"
}

func (c *cli) agentCommand() *cobra.Command {
	root := &cobra.Command{Use: "agent", Short: "发现、接入和诊断本机 Agent（用户级 MCP）"}
	for _, op := range []struct{ name, help string }{
		{"list", "查看 Codex、Claude Code、Cursor、VS Code 和 Gemini CLI 的发现结果"},
		{"install", "批量注册 dayknow，保留已有设置和工具审批"},
		{"doctor", "检查注册、MCP 握手和可用工具，不调用模型或写入笔记"},
	} {
		cmd := &cobra.Command{Use: op.name + " [codex|claude|cursor|vscode|gemini ...]", Short: op.help, RunE: c.runAgent}
		if op.name != "list" {
			cmd.Long = op.help + "。默认绑定 dayknow 命名空间。用 --space 指定单一空间，--default 只读。按用户配置，对所有项目生效。"
			cmd.Flags().BoolVar(&c.readOnly, "read-only", false, "仅开放读取工具")
		}
		if op.name == "install" {
			cmd.Flags().BoolVar(&c.dryRun, "dry-run", false, "预览变更，不写配置")
		}
		root.AddCommand(cmd)
	}
	return root
}

func (c *cli) runAgent(cmd *cobra.Command, names []string) error {
	ctx := cmd.Context()
	if c.personal || c.global || cmd.Name() == "list" && (c.def || len(c.spaces) > 0) {
		return store.ErrInvalid
	}
	all, err := agentsetup.Discover()
	if err != nil {
		return err
	}
	targets, err := agentsetup.Select(all, names)
	if err != nil {
		return fmt.Errorf("%w: %v", store.ErrInvalid, err)
	}
	report := agentReport{ClientAccess: "unverified", Server: "not_checked", ReadOnly: c.readOnly}
	list, install := cmd.Name() == "list", cmd.Name() == "install"
	var desired agentsetup.Server
	if !list {
		if c.def {
			c.readOnly = true
		} else if len(c.spaces) == 0 {
			c.spaces = []string{"dayknow"}
		}
		report.ReadOnly = c.readOnly
		home, cfg, err := store.InspectLibrary(ctx, c.options())
		if err != nil {
			return err
		}
		c.english = cfg.Display.Language == "en"
		report.Home, report.Review = home, cfg.Review.Mode
		desired.Command, err = os.Executable()
		if err != nil {
			return err
		}
		desired.Args = []string{"mcp", "--home", home}
		if len(c.spaces) == 0 {
			report.Space = "--default"
			desired.Args = append(desired.Args, "--default")
		} else {
			name := c.spaces[0]
			if name == "." || name == ".." || strings.Contains(name, "/") {
				name, _, err = project.Resolve(ctx, name)
				if err != nil {
					return err
				}
			}
			report.Space = name
			desired.Args = append(desired.Args, "--space", name)
		}
		if c.readOnly {
			desired.Args = append(desired.Args, "--read-only")
		}
	}
	failed, checked := false, 0
	configured, changed := false, false
	for _, target := range targets {
		res := agentsetup.Result{Client: target, Status: "not_detected", Next: "none"}
		switch {
		case list:
			if target.DetectedBy != "" {
				res.Status = "detected"
			}
		case len(names) == 0 && target.DetectedBy == "":
		case len(names) == 0 && target.DetectedBy == "directory":
			res.Status, res.Next = "skipped", "specify_client_if_installed"
		default:
			checked++
			res = target.Inspect(desired, install, c.dryRun)
			switch res.Status {
			case "configured":
				configured = true
			case "installed":
				changed = true
			case "would_install":
			default:
				failed = true
			}
		}
		report.Clients = append(report.Clients, res)
	}
	if !list && checked == 0 {
		failed = true
	}
	if cmd.Name() == "doctor" && configured {
		report.Server = "failed"
		if err := agentsetup.Probe(ctx, desired, c.readOnly); err != nil {
			failed = true
		} else if c.readOnly {
			report.Server = "read_only"
		} else {
			report.Server = "read_and_propose"
		}
	}
	if !c.json {
		c.showAgents(report, list, changed, checked)
	}
	if failed {
		return &agentFailure{report}
	}
	if c.json {
		return c.print(report)
	}
	return nil
}

func (c *cli) showAgents(report agentReport, list, changed bool, checked int) {
	if !list {
		fmt.Println(c.label("知识库", "Library"), safe(report.Home), "·", safe(report.Space), "· review.mode", report.Review)
		access := c.label("读取和提交", "read and propose")
		if c.readOnly {
			access = c.label("只读", "read only")
		}
		fmt.Println(c.label("目标权限", "Requested access"), access, "·", c.label("客户端读写授权未验证", "Client permissions unverified"))
		if report.Server == "read_only" || report.Server == "read_and_propose" {
			fmt.Println(c.label("MCP 握手通过，工具清单符合预期。", "MCP handshake and tool list verified."))
		}
		if report.Server == "failed" {
			fmt.Println(c.label("MCP 检查失败，请运行 dk doctor 检查知识库和索引。", "MCP check failed. Run dk doctor to check the library and index."))
		}
	}
	for _, row := range report.Clients {
		fmt.Printf("%-8s %s · %s", row.Name, c.agentLabel(row.Status), safe(row.Path))
		if row.DetectedBy != "" {
			fmt.Print(" · ", c.agentLabel(row.DetectedBy))
		}
		if row.Next != "none" && row.Status != "installed" && row.Status != "would_install" {
			fmt.Print(" · ", c.agentLabel(row.Next))
		}
		fmt.Println()
	}
	if changed {
		fmt.Println(c.label("重启已接入的客户端，并按提示确认授权。", "Restart configured clients and review their permission prompts."))
	}
	if !list && checked == 0 {
		fmt.Println(c.label("未发现客户端，可显式指定名称。", "No client detected. Specify a client by name."))
	}
}

func (c *cli) agentLabel(code string) string {
	if !c.english {
		if label, ok := map[string]string{
			"executable": "找到命令", "application": "找到应用", "config": "发现配置", "directory": "仅发现目录",
			"detected": "已发现", "not_detected": "未发现", "configured": "配置匹配", "skipped": "已跳过",
			"installed": "已写入", "would_install": "将添加", "disabled": "已停用", "conflict": "配置冲突",
			"invalid_config": "配置无效", "unreadable": "文件不可用", "missing": "尚未接入", "write_failed": "写入失败",
			"invalid_target": "路径或空间无效", "check_home_and_space": "检查路径和空间名",
			"specify_client_if_installed": "已安装时可指定客户端名称", "check_client_settings": "检查客户端设置",
			"check_command_home_space_and_options": "核对执行文件、库、空间和只读选项",
			"check_file_and_permissions":           "检查文件、链接和权限", "repair_config": "检查配置格式",
			"run_install": "运行 dk agent install", "check_permissions_and_retry": "检查权限和并发修改后重试",
		}[code]; ok {
			return label
		}
	}
	return strings.ReplaceAll(code, "_", " ")
}
