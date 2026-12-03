package uds

import "net"

// Logger receives peer-cred rejection warnings. Callers typically adapt
// *zap.Logger; platform keeps a minimal interface to avoid pulling zap into
// this seam.
type Logger interface {
	Warn(msg string, err error)
}

// nopLogger discards warnings.
type nopLogger struct{}

func (nopLogger) Warn(string, error) {}

// WrapPeerCred wraps ln so Accept only returns connections whose peer UID
// matches this process's UID (SO_PEERCRED on Linux). On platforms without
// SO_PEERCRED, Accept passes connections through unchanged. A nil logger
// discards rejection warnings.
func WrapPeerCred(ln net.Listener, logger Logger) net.Listener {
	if logger == nil {
		logger = nopLogger{}
	}
	return &peerCredListener{Listener: ln, logger: logger}
}

// peerCredListener wraps a Unix domain socket listener so that Accept only
// returns connections whose peer UID matches this process's UID.
type peerCredListener struct {
	net.Listener
	logger Logger
}

func (l *peerCredListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		uc, ok := conn.(*net.UnixConn)
		if !ok {
			_ = conn.Close()
			continue
		}
		if err := verifyPeerUID(uc); err != nil {
			l.logger.Warn("local control connection rejected", err)
			_ = conn.Close()
			continue
		}
		return conn, nil
	}
}
