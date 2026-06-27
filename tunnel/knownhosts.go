package tunnel

import (
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

var khMu sync.Mutex

// trustOnFirstUse реализует TOFU-проверку ключа хоста: при первом подключении
// ключ запоминается в %APPDATA%\klad\known_hosts, при последующих - сверяется.
// Это безопаснее, чем InsecureIgnoreHostKey: защищает от подмены VPS после
// первого успешного коннекта.
func trustOnFirstUse() ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		khMu.Lock()
		defer khMu.Unlock()

		host, _, err := net.SplitHostPort(hostname)
		if err != nil {
			host = hostname
		}
		fingerprint := base64.StdEncoding.EncodeToString(key.Marshal())
		line := host + " " + key.Type() + " " + fingerprint

		path := knownHostsPath()
		known, _ := os.ReadFile(path)
		for _, l := range strings.Split(string(known), "\n") {
			l = strings.TrimSpace(l)
			if l == "" {
				continue
			}
			parts := strings.Fields(l)
			if len(parts) >= 3 && parts[0] == host {
				if parts[1] == key.Type() && parts[2] == fingerprint {
					return nil // ключ совпал
				}
				// Тип ключа тот же, но отпечаток другой - возможная подмена.
				if parts[1] == key.Type() {
					return fmt.Errorf("ключ хоста %s изменился - возможна подмена VPS (MITM). "+
						"Если вы переустанавливали сервер, удалите его строку из %s", host, path)
				}
			}
		}

		// Первое подключение к этому хосту - запоминаем ключ.
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			return nil // не смогли записать - не блокируем работу
		}
		defer f.Close()
		f.WriteString(line + "\n")
		return nil
	}
}

func knownHostsPath() string {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	d := filepath.Join(dir, "klad")
	os.MkdirAll(d, 0700)
	return filepath.Join(d, "known_hosts")
}
