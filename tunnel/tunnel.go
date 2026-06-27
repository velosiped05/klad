package tunnel

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type Tunnel struct {
	config   *ssh.ClientConfig
	addr     string
	client   *ssh.Client
	listener net.Listener
	done     chan struct{}

	mu      sync.Mutex
	running bool
}

func New(host string, port int, user, keyPath string) (*Tunnel, error) {
	signer, err := loadKey(keyPath)
	if err != nil {
		return nil, fmt.Errorf("SSH ключ: %w", err)
	}

	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: trustOnFirstUse(),
		Timeout:         10 * time.Second,
	}

	return &Tunnel{
		config: cfg,
		addr:   fmt.Sprintf("%s:%d", host, port),
		done:   make(chan struct{}),
	}, nil
}

func loadKey(path string) (ssh.Signer, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("не могу прочитать ключ %s: %w", path, err)
		}
		return ssh.ParsePrivateKey(data)
	}

	home, _ := os.UserHomeDir()
	for _, name := range []string{"id_tunnel", "id_ed25519", "id_rsa", "id_ecdsa", "identity"} {
		full := filepath.Join(home, ".ssh", name)
		if data, err := os.ReadFile(full); err == nil {
			return ssh.ParsePrivateKey(data)
		}
	}
	return nil, errors.New("SSH ключ не найден. Укажите путь в настройках")
}

func (t *Tunnel) Start(socksPort int) error {
	client, err := ssh.Dial("tcp", t.addr, t.config)
	if err != nil {
		return fmt.Errorf("SSH подключение: %w", err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", socksPort))
	if err != nil {
		client.Close()
		return fmt.Errorf("SOCKS listen: %w", err)
	}

	t.mu.Lock()
	t.client = client
	t.listener = ln
	t.running = true
	t.done = make(chan struct{})
	t.mu.Unlock()

	go t.keepAlive()
	go t.acceptLoop()
	return nil
}

// keepAlive шлёт SSH keepalive-запросы, чтобы соединение не умирало тихо
// за NAT/файрволом. При первой же ошибке туннель помечается мёртвым.
func (t *Tunnel) keepAlive() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-t.done:
			return
		case <-ticker.C:
			t.mu.Lock()
			client := t.client
			t.mu.Unlock()
			if client == nil {
				return
			}
			if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				t.markDead()
				return
			}
		}
	}
}

func (t *Tunnel) markDead() {
	t.mu.Lock()
	t.running = false
	t.mu.Unlock()
}

func (t *Tunnel) acceptLoop() {
	for {
		conn, err := t.listener.Accept()
		if err != nil {
			return
		}
		go t.handleConn(conn)
	}
}

func (t *Tunnel) handleConn(conn net.Conn) {
	defer conn.Close()

	// SOCKS5 handshake
	buf := make([]byte, 2)
	if _, err := conn.Read(buf); err != nil {
		return
	}
	if buf[0] != 5 {
		return
	}

	nMethods := int(buf[1])
	if nMethods > 0 {
		methods := make([]byte, nMethods)
		if _, err := conn.Read(methods); err != nil {
			return
		}
	}
	conn.Write([]byte{5, 0}) // no auth

	// Get request
	hdr := make([]byte, 4)
	if _, err := conn.Read(hdr); err != nil {
		return
	}
	if hdr[0] != 5 || hdr[1] != 1 {
		return
	}

	var host string
	switch hdr[3] {
	case 1: // IPv4
		ip := make([]byte, 4)
		conn.Read(ip)
		host = net.IP(ip).String()
	case 3: // domain
		lenBuf := make([]byte, 1)
		conn.Read(lenBuf)
		domain := make([]byte, int(lenBuf[0]))
		conn.Read(domain)
		host = string(domain)
	case 4: // IPv6
		ip := make([]byte, 16)
		conn.Read(ip)
		host = net.IP(ip).String()
	}

	portBuf := make([]byte, 2)
	conn.Read(portBuf)
	port := int(portBuf[0])<<8 | int(portBuf[1])

	target := fmt.Sprintf("%s:%d", host, port)

	t.mu.Lock()
	client := t.client
	t.mu.Unlock()
	if client == nil {
		conn.Write([]byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}

	remote, err := client.Dial("tcp", target)
	if err != nil {
		conn.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer remote.Close()

	conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})

	go transfer(conn, remote)
	transfer(remote, conn)
}

func transfer(dst net.Conn, src net.Conn) {
	defer dst.Close()
	defer src.Close()
	buf := make([]byte, 32768)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (t *Tunnel) Stop() {
	t.mu.Lock()
	t.running = false
	ln := t.listener
	client := t.client
	done := t.done
	t.listener = nil
	t.client = nil
	t.mu.Unlock()

	if ln != nil {
		ln.Close()
	}
	if client != nil {
		client.Close()
	}
	if done != nil {
		close(done)
	}
}

func (t *Tunnel) Running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running
}
