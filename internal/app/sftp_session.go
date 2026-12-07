package app

import (
	"context"
	"net"

	"finallyshell/internal/remotefs"
	"finallyshell/internal/sshx"
)

// connectSFTP opens s's host over SSH and its files, without a shell: the
// session is the file panel (sftpview.go), and it closes with it.
func (a *App) connectSFTP(s *Session, secret string) {
	if s.cancel != nil {
		s.cancel()
	}
	s.status, s.err, s.hostKeyQ = statusConnecting, nil, nil
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.ctx = cancel, ctx
	opts, err := a.dialOptions(s.Host, secret, func(q *sshx.HostKeyQuestion) { a.post(func() { s.hostKeyQ = q }) })
	if err != nil {
		s.status, s.err = statusFailed, err
		a.assetLogin(s.Host, false)
		return
	}
	opts.KeepAlive = a.keepAlive()
	h := *s.Host
	passphrase := a.storedPassphrase(s.Host)
	fail := func(err error) {
		a.post(func() {
			s.status, s.err = statusFailed, err
			if ctx.Err() == nil {
				a.assetLogin(s.Host, false)
				a.loginFailed(s, err)
			}
		})
	}
	go func() {
		if passphrase != nil {
			opts.Passphrase = passphrase(ctx)
		}
		client, err := sshx.Dial(&h, opts)
		if err != nil {
			fail(err)
			return
		}
		sc, err := remotefs.NewClient(client)
		if err != nil {
			client.Close()
			fail(err)
			return
		}
		home, _ := sc.Getwd()
		if home == "" {
			home = "/"
		}
		ip := h.Addr
		if addr, ok := client.RemoteAddr().(*net.TCPAddr); ok {
			ip = addr.IP.String()
		}
		a.post(func() {
			if ctx.Err() != nil {
				sc.Close()
				client.Close()
				return
			}
			s.client, s.ip, s.sftp = client, ip, sc
			s.files = fileState{}
			s.files.init()
			s.status, s.err = statusConnected, nil
			a.assetLogin(s.Host, true)
			a.noteConnected(s.Host)
			a.openDir(s, home)
		})
	}()
}
