package monitor

import (
	"fmt"
	"net"
	"time"
)

type Checker struct {
	socksAddr  string
	bridgeAddr string
	targetHost string
}

func New(socksPort, bridgePort int, targetHost string) *Checker {
	return &Checker{
		socksAddr:  fmt.Sprintf("127.0.0.1:%d", socksPort),
		bridgeAddr: fmt.Sprintf("127.0.0.1:%d", bridgePort),
		targetHost: targetHost,
	}
}

func (c *Checker) CheckTunnel() bool {
	conn, err := net.DialTimeout("tcp", c.socksAddr, 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()

	// SOCKS5 handshake
	conn.Write([]byte{5, 1, 0})
	resp := make([]byte, 2)
	if _, err := conn.Read(resp); err != nil || resp[0] != 5 || resp[1] != 0 {
		return false
	}

	// Try connecting through SOCKS5 to target
	host, portStr, _ := net.SplitHostPort(c.targetHost)
	port := 443
	fmt.Sscanf(portStr, "%d", &port)

	req := []byte{5, 1, 0, 3, byte(len(host))}
	req = append(req, []byte(host)...)
	req = append(req, byte(port>>8), byte(port))
	conn.Write(req)

	connResp := make([]byte, 10)
	n, _ := conn.Read(connResp)
	return n >= 2 && connResp[0] == 5 && connResp[1] == 0
}

func (c *Checker) CheckBridge() bool {
	conn, err := net.DialTimeout("tcp", c.bridgeAddr, 1*time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (c *Checker) CheckAll() (tunnel, bridge bool) {
	return c.CheckTunnel(), c.CheckBridge()
}
