// Package webui отдаёт страницу настроек прямо из приложения.
// Сервер слушает только 127.0.0.1 на случайном порту и защищён
// одноразовым токеном, поэтому посторонние процессы доступа не получают.
package webui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"klad/config"
)

type Server struct {
	get  func() config.Config
	save func(config.Config) error

	mu      sync.Mutex
	token   string
	url     string
	started bool
}

func New(get func() config.Config, save func(config.Config) error) *Server {
	return &Server{get: get, save: save}
}

// Open запускает (один раз) локальный сервер и открывает страницу настроек
// в браузере по умолчанию.
func (s *Server) Open() error {
	s.mu.Lock()
	if !s.started {
		if err := s.startLocked(); err != nil {
			s.mu.Unlock()
			return err
		}
	}
	url := s.url
	s.mu.Unlock()

	return openBrowser(url)
}

func (s *Server) startLocked() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}

	buf := make([]byte, 16)
	rand.Read(buf)
	s.token = hex.EncodeToString(buf)

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleForm)
	mux.HandleFunc("/save", s.handleSave)

	s.url = fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), s.token)
	s.started = true

	go http.Serve(ln, mux)
	return nil
}

func (s *Server) checkToken(r *http.Request) bool {
	s.mu.Lock()
	tok := s.token
	s.mu.Unlock()
	return tok != "" && r.URL.Query().Get("t") == tok
}

func (s *Server) handleForm(w http.ResponseWriter, r *http.Request) {
	if !s.checkToken(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(s.render(s.get(), "")))
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	if !s.checkToken(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/?t="+s.tokenValue(), http.StatusSeeOther)
		return
	}
	r.ParseForm()

	cfg := s.get()
	cfg.Mode = "self"
	cfg.SSHHost = strings.TrimSpace(r.FormValue("ssh_host"))
	cfg.SSHUser = strings.TrimSpace(r.FormValue("ssh_user"))
	cfg.SSHPort = atoiDefault(r.FormValue("ssh_port"), cfg.SSHPort)
	cfg.SSHKeyPath = strings.TrimSpace(r.FormValue("ssh_key_path"))
	cfg.SocksPort = atoiDefault(r.FormValue("socks_port"), cfg.SocksPort)
	cfg.BridgePort = atoiDefault(r.FormValue("bridge_port"), cfg.BridgePort)
	cfg.ProxyTarget = strings.TrimSpace(r.FormValue("proxy_target"))
	cfg.CheckInterval = atoiDefault(r.FormValue("check_interval"), cfg.CheckInterval)
	cfg.AutoRestart = r.FormValue("auto_restart") == "on"
	cfg.Autostart = r.FormValue("autostart") == "on"
	cfg.Normalize()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.save(cfg); err != nil {
		w.Write([]byte(s.render(cfg, "Ошибка: "+err.Error())))
		return
	}
	w.Write([]byte(s.render(cfg, "OK")))
}

func (s *Server) tokenValue() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *Server) render(c config.Config, status string) string {
	banner := ""
	if status == "OK" {
		banner = `<div class="banner ok">Настройки сохранены и применены. Можно закрыть вкладку.</div>`
	} else if status != "" {
		banner = `<div class="banner err">` + html.EscapeString(status) + `</div>`
	}

	tok := s.tokenValue()
	return fmt.Sprintf(pageTpl,
		attr(c.VPSRefURL),
		banner,
		tok,
		attr(c.SSHHost),
		attr(c.SSHUser),
		c.SSHPort,
		attr(c.SSHKeyPath),
		c.SocksPort,
		c.BridgePort,
		attr(c.ProxyTarget),
		c.CheckInterval,
		checked(c.AutoRestart),
		checked(c.Autostart),
	)
}

func attr(s string) string  { return html.EscapeString(s) }
func checked(b bool) string { if b { return "checked" }; return "" }

func atoiDefault(s string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return def
}

func openBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

const pageTpl = `<!doctype html>
<html lang="ru"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Klad - настройки</title>
<style>
:root{--bg:#1f1e1d;--card:#2a2826;--line:#3a3836;--fg:#ece9e3;--muted:#9b958c;--accent:#d97757;}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.5 -apple-system,Segoe UI,Roboto,sans-serif;display:flex;justify-content:center;padding:32px 16px}
.wrap{width:100%%;max-width:520px}
h1{font-size:20px;margin:0 0 4px;display:flex;align-items:center;gap:10px}
.dot{width:12px;height:12px;border-radius:50%%;background:var(--accent)}
.sub{color:var(--muted);margin:0 0 20px;font-size:13px}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:20px;margin-bottom:16px}
.card h2{font-size:13px;text-transform:uppercase;letter-spacing:.5px;color:var(--muted);margin:0 0 14px}
label{display:block;margin-bottom:14px}
label .t{display:block;margin-bottom:5px;font-size:13px;color:var(--muted)}
input[type=text],input[type=number]{width:100%%;background:var(--bg);border:1px solid var(--line);border-radius:8px;color:var(--fg);padding:9px 11px;font-size:14px;outline:none}
input:focus{border-color:var(--accent)}
.row{display:flex;gap:12px}
.row>label{flex:1}
.check{display:flex;align-items:center;gap:9px;margin-bottom:12px;cursor:pointer}
.check input{width:17px;height:17px;accent-color:var(--accent)}
.check .t{margin:0}
button{background:var(--accent);color:#fff;border:0;border-radius:8px;padding:11px 18px;font-size:15px;font-weight:600;cursor:pointer;width:100%%}
button:hover{filter:brightness(1.07)}
.hint{color:var(--muted);font-size:12px;margin-top:-8px;margin-bottom:14px}
.banner{padding:11px 14px;border-radius:8px;margin-bottom:16px;font-size:14px}
.banner.ok{background:#1f3a2a;color:#8fe3ab;border:1px solid #2c5a3e}
.banner.err{background:#3a1f1f;color:#f0a3a3;border:1px solid #5a2c2c}
.help{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:14px 18px;margin-bottom:16px}
.help summary{cursor:pointer;font-weight:600;color:var(--accent);outline:none}
.help ol{margin:12px 0 4px;padding-left:20px}
.help li{margin-bottom:9px}
.help code{background:var(--bg);border:1px solid var(--line);border-radius:6px;padding:2px 6px;font-size:12.5px;word-break:break-all;display:inline-block}
.help .note{color:var(--muted);font-size:12.5px;margin-top:6px}
.vpsbtn{display:inline-block;margin:4px 0 8px;background:var(--accent);color:#fff;text-decoration:none;padding:9px 14px;border-radius:8px;font-weight:600;font-size:13.5px}
.vpsbtn:hover{filter:brightness(1.07)}
.vpspromo{color:var(--muted);font-size:12.5px;margin:0 0 12px;line-height:1.45}
.vpspromo b{color:var(--fg)}
</style></head>
<body><div class="wrap">
<h1><span class="dot"></span>Klad - настройки</h1>
<p class="sub">Туннель для доступа к Claude AI через ваш VPS</p>
<details class="help" open><summary>Что сделать на VPS (один раз)</summary>
<a class="vpsbtn" href="%s" target="_blank" rel="noopener">🚀 Арендовать VPS у Aeza (бонус 15%%)</a>
<div class="vpspromo">Зарегистрируйтесь по этой кнопке и получите <b>+15%% бонусом</b> на первое пополнение. Подойдёт <b>самый дешёвый зарубежный тариф</b> (Германия или Нидерланды, от ~300 ₽/мес) - для туннеля этого хватает с большим запасом.</div>
<ol>
<li>Возьмите любой Linux-VPS вне РФ — Германия или Нидерланды (Ubuntu/Debian).</li>
<li>В PowerShell на этом компьютере создайте ключ:<br><code>ssh-keygen -t ed25519 -f $HOME\.ssh\id_tunnel</code><br>на вопрос про пароль просто нажмите Enter (дважды).</li>
<li>Отправьте ключ на сервер (замените АДРЕС на IP вашего VPS):<br><code>type $HOME\.ssh\id_tunnel.pub | ssh root@АДРЕС "mkdir -p ~/.ssh &amp;&amp; cat &gt;&gt; ~/.ssh/authorized_keys"</code><br>один раз введёте пароль от сервера.</li>
<li>Всё. Больше на сервере ничего ставить и настраивать не нужно.</li>
<li>Ниже впишите адрес сервера, пользователя (обычно <code>root</code>) и путь к ключу <code>id_tunnel</code> - и нажмите «Сохранить».</li>
</ol>
<div class="note">Не подключается? На сервере в /etc/ssh/sshd_config должно быть <code>AllowTcpForwarding yes</code> - обычно так и есть по умолчанию.</div>
</details>
%s
<form method="post" action="/save?t=%s">
<div class="card">
<h2>Подключение к VPS (SSH)</h2>
<label><span class="t">Адрес сервера</span><input type="text" name="ssh_host" value="%s" placeholder="123.45.67.89" autofocus></label>
<div class="row">
<label><span class="t">Пользователь</span><input type="text" name="ssh_user" value="%s" placeholder="root"></label>
<label><span class="t">Порт</span><input type="number" name="ssh_port" value="%d"></label>
</div>
<label><span class="t">Путь к SSH-ключу</span><input type="text" name="ssh_key_path" value="%s" placeholder="оставьте пустым - поиск в ~/.ssh"></label>
<div class="hint">Пусто = автопоиск id_tunnel / id_ed25519 / id_rsa в папке .ssh</div>
</div>
<div class="card">
<h2>Локальные порты</h2>
<div class="row">
<label><span class="t">SOCKS5</span><input type="number" name="socks_port" value="%d"></label>
<label><span class="t">HTTP-бридж</span><input type="number" name="bridge_port" value="%d"></label>
</div>
<label><span class="t">Целевой хост API</span><input type="text" name="proxy_target" value="%s"></label>
</div>
<div class="card">
<h2>Поведение</h2>
<label><span class="t">Интервал проверки, сек</span><input type="number" name="check_interval" value="%d"></label>
<label class="check"><input type="checkbox" name="auto_restart" %s><span class="t">Авторестарт при обрыве</span></label>
<label class="check"><input type="checkbox" name="autostart" %s><span class="t">Запускать вместе с Windows</span></label>
</div>
<button type="submit">Сохранить и применить</button>
</form>
</div></body></html>`
