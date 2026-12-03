//go:build linux

package uds

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// PeerCredSupported reports whether SO_PEERCRED enforcement is available on
// this platform.
const PeerCredSupported = true

// verifyPeerUID checks that the process on the other end of a Unix domain
// socket connection shares the current process's UID (SO_PEERCRED), so only
// the local operator — not other local users on a shared host — can reach
// the control API.
func verifyPeerUID(conn *net.UnixConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return fmt.Errorf("peer cred: syscall conn: %w", err)
	}

	var ucred *unix.Ucred
	var credErr error
	if ctrlErr := raw.Control(func(fd uintptr) {
		ucred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); ctrlErr != nil {
		return fmt.Errorf("peer cred: control: %w", ctrlErr)
	}
	if credErr != nil {
		return fmt.Errorf("peer cred: getsockopt(SO_PEERCRED): %w", credErr)
	}

	self := uint32(os.Getuid())
	if ucred.Uid != self {
		return fmt.Errorf("peer cred: connecting uid %d does not match self %d", ucred.Uid, self)
	}
	return nil
}
