//go:build !linux

package platform

import (
	"errors"
	"net"
)

func Lock(string) (func(), error) {
	return nil, errors.New("taskosd requires Linux; use the devcontainer or Codespaces")
}
func PeerAllowed(net.Conn) bool { return false }
