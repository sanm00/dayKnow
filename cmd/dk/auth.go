package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/sanm00/dayKnow/internal/credentials"
	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func readAPIKey(pipe bool, endpoint string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if pipe {
		if term.IsTerminal(fd) {
			return nil, fmt.Errorf("%w: --stdin 仅接受管道或重定向", store.ErrInvalid)
		}
		b, err := io.ReadAll(io.LimitReader(os.Stdin, credentials.MaxKey+3))
		if err != nil {
			return nil, errors.New("无法读取 API Key")
		}
		return bytes.TrimSuffix(bytes.TrimSuffix(b, []byte("\n")), []byte("\r")), nil
	}
	if !term.IsTerminal(fd) {
		return nil, fmt.Errorf("%w: 请在终端输入 API Key，或通过 --stdin 从管道读取", store.ErrInvalid)
	}
	fmt.Fprintf(os.Stderr, "远程服务 %q\nAPI Key（隐藏输入，替换本库已存密钥）> ", endpoint)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, errors.New("无法读取 API Key")
	}
	return b, nil
}

func (c *cli) auth(cmd *cobra.Command, s *store.Store, action string) error {
	pipe, _ := cmd.Flags().GetBool("stdin")
	if cmd.Flags().Changed("stdin") && action != "login" {
		return store.ErrInvalid
	}
	switch action {
	case "login":
		if err := s.Config.Validate(); err != nil {
			return err
		}
		b, err := readAPIKey(pipe, s.Config.Remote.BaseURL)
		if err != nil {
			return err
		}
		defer clear(b)
		if err := s.SaveKey(cmd.Context(), string(b)); err != nil {
			return err
		}
	case "logout":
		if err := s.Logout(cmd.Context()); err != nil {
			return err
		}
	case "status":
	default:
		return store.ErrInvalid
	}
	status := s.AuthStatus()
	if c.json {
		return c.print(object{"action": action, "source": status.Source, "file_status": status.File, "remote_enabled": s.Config.Remote.Enabled})
	}
	switch action {
	case "login":
		fmt.Println("已保存到本库 auth.json（明文，权限 0600），未验证远程连接")
	case "logout":
		fmt.Println("本库已无文件密钥")
	}
	fmt.Printf("远程启用 %t · 密钥来源 %s · auth.json %s\n", s.Config.Remote.Enabled, status.Source, status.File)
	if status.Source == "environment" {
		fmt.Println("当前优先使用环境变量，退出登录不会清除环境变量")
	}
	if status.File == "mismatch" {
		fmt.Println("服务地址或密钥变量名已变化，文件密钥未使用。请核对配置后重新登录")
	}
	return nil
}
