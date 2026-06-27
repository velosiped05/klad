package proxy

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

type Bridge struct {
	listen     string
	socksAddr  string
	targetHost string
	server     *http.Server
	running    bool
}

func New(listen, socksAddr, targetHost string) *Bridge {
	return &Bridge{
		listen:     listen,
		socksAddr:  socksAddr,
		targetHost: targetHost,
	}
}

func (b *Bridge) Start() error {
	dialer, err := proxy.SOCKS5("tcp", b.socksAddr, nil, &net.Dialer{Timeout: 10 * time.Second})
	if err != nil {
		return fmt.Errorf("SOCKS5 dialer: %w", err)
	}

	b.server = &http.Server{
		Addr:    b.listen,
		Handler: b.handler(dialer),
	}

	ln, err := net.Listen("tcp", b.listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	b.running = true
	go b.server.Serve(ln)
	return nil
}

func (b *Bridge) Stop() {
	if b.server != nil {
		b.server.Close()
	}
	b.running = false
}

func (b *Bridge) Running() bool { return b.running }

func (b *Bridge) handler(dialer proxy.Dialer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			b.handleConnect(w, r, dialer)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
	})
}

func (b *Bridge) handleConnect(w http.ResponseWriter, r *http.Request, dialer proxy.Dialer) {
	target := r.Host
	if !strings.Contains(target, ":") {
		target += ":443"
	}

	conn, err := dialer.Dial("tcp", target)
	if err != nil {
		http.Error(w, "Proxy error: "+err.Error(), http.StatusBadGateway)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		conn.Close()
		return
	}

	client, _, err := hijacker.Hijack()
	if err != nil {
		conn.Close()
		http.Error(w, "Hijack error", http.StatusServiceUnavailable)
		return
	}

	client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	go transfer(conn, client)
	go transfer(client, conn)
}

func transfer(dst io.WriteCloser, src io.ReadCloser) {
	defer dst.Close()
	defer src.Close()
	io.Copy(dst, src)
}
