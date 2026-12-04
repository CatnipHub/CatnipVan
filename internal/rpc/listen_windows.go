//go:build windows

package rpc

import (
	"net"
	"os"
	"strings"

	winio "github.com/Microsoft/go-winio"
)

func listenAddr(listen string) (net.Listener, error) {
	switch {
	case strings.HasPrefix(listen, "unix://"):
		path := strings.TrimPrefix(listen, "unix://")
		_ = os.Remove(path)
		return net.Listen("unix", path)
	case strings.HasPrefix(listen, "tcp://"):
		return net.Listen("tcp", strings.TrimPrefix(listen, "tcp://"))
	case strings.HasPrefix(listen, "pipe:"):
		name := strings.TrimPrefix(listen, "pipe:")
		if name == "" {
			name = `\\.\pipe\CatnipVan`
		} else if !strings.HasPrefix(name, `\\.\pipe\`) {
			name = `\\.\pipe\` + name
		}
		return winio.ListenPipe(name, nil)
	case strings.HasPrefix(listen, "npipe:"):
		name := strings.TrimPrefix(listen, "npipe:")
		if !strings.HasPrefix(name, `\\.\pipe\`) {
			name = `\\.\pipe\` + name
		}
		return winio.ListenPipe(name, nil)
	default:
		if strings.Contains(listen, `\`) {
			return winio.ListenPipe(listen, nil)
		}
		return net.Listen("tcp", listen)
	}
}
