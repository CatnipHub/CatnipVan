//go:build !windows

package rpc

import (
	"net"
	"os"
	"strings"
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
		return net.Listen("tcp", "127.0.0.1:17888")
	default:
		return net.Listen("tcp", listen)
	}
}
