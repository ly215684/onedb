// Package tunnel 通过 SSH 建立本地端口转发。
package tunnel

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"

	"golang.org/x/crypto/ssh"

	"github.com/ly215684/onedb/internal/model"
)

// Handle 是一条已建立的隧道。
type Handle struct {
	LocalPort int

	listener net.Listener
	client   *ssh.Client
	once     sync.Once
}

// Open 在 127.0.0.1 上监听随机端口，把连接转发到 SSH 对端可访问的 target。
func Open(cfg model.SSHTunnel, targetHost string, targetPort int) (*Handle, error) {
	auth := make([]ssh.AuthMethod, 0, 1)
	if cfg.AuthType == model.SSHAuthPrivateKey {
		var (
			signer ssh.Signer
			err    error
		)
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.PrivateKey), []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("解析 SSH 私钥失败: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	} else {
		auth = append(auth, ssh.Password(cfg.Password))
	}

	client, err := ssh.Dial("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            auth,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		return nil, fmt.Errorf("SSH 连接失败: %w", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("SSH 本地端口监听失败: %w", err)
	}

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		listener.Close()
		client.Close()
		return nil, fmt.Errorf("SSH 本地端口监听失败")
	}

	h := &Handle{LocalPort: addr.Port, listener: listener, client: client}
	go h.serve(targetHost, targetPort)
	return h, nil
}

func (h *Handle) serve(targetHost string, targetPort int) {
	target := net.JoinHostPort(targetHost, strconv.Itoa(targetPort))
	for {
		local, err := h.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			remote, err := h.client.Dial("tcp", target)
			if err != nil {
				local.Close()
				return
			}
			pipe(local, remote)
		}()
	}
}

func pipe(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(a, b)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(b, a)
	}()
	wg.Wait()
	a.Close()
	b.Close()
}

// Close 关闭监听与 SSH 连接。
func (h *Handle) Close() {
	h.once.Do(func() {
		if h.listener != nil {
			h.listener.Close()
		}
		if h.client != nil {
			h.client.Close()
		}
	})
}