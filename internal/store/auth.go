package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sanm00/dayKnow/internal/credentials"
	"github.com/sanm00/dayKnow/internal/remote"
)

func (s *Store) RemoteClient() remote.Client {
	return remote.Client{Config: s.Config.Remote, Home: s.home}
}

func (s *Store) AuthStatus() credentials.Status {
	return credentials.Inspect(s.home, s.Config.Remote)
}

// SaveKey and Logout are local administration operations. Neither updates
// remote configuration, note grants or the caller's environment.
func (s *Store) SaveKey(ctx context.Context, key string) error {
	if err := s.Config.Validate(); err != nil {
		return err
	}
	b, ok := credentials.Marshal(s.Config.Remote, key)
	defer clear(b)
	if !ok {
		return fmt.Errorf("%w: API Key 必须是单行非空可见 ASCII 字符，不含空格，最多 %d 字节", ErrInvalid, credentials.MaxKey)
	}
	return s.mutate(ctx, func() error {
		cfg, err := s.currentConfig()
		if err != nil {
			return err
		}
		if cfg.Remote != s.Config.Remote {
			return ErrConflict
		}
		switch s.AuthStatus().File {
		case "ready", "missing", "mismatch":
			return write(filepath.Join(s.home, credentials.Filename), b, true)
		default:
			return fmt.Errorf("%w: 请检查库目录及 auth.json 的格式、归属和权限", ErrInvalid)
		}
	})
}

func (s *Store) Logout(ctx context.Context) error {
	return s.mutate(ctx, func() error {
		switch s.AuthStatus().File {
		case "missing":
			return nil
		case "ready", "mismatch":
			return os.Remove(filepath.Join(s.home, credentials.Filename))
		default:
			return fmt.Errorf("%w: 拒绝删除异常的 auth.json，请检查文件及目录权限", ErrInvalid)
		}
	})
}
