//go:build !linux

package uds

import "net"

// PeerCredSupported reports whether SO_PEERCRED enforcement is available on
// this platform. SO_PEERCRED is Linux-specific; other platforms rely on
// filesystem mode (0600 socket / 0700 directory) enforcement only.
const PeerCredSupported = false

// verifyPeerUID is a no-op on platforms without SO_PEERCRED support.
func verifyPeerUID(*net.UnixConn) error {
	return nil
}
