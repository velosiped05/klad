package webui

import (
	"strings"
	"testing"

	"klad/config"
)

func TestRenderNoFormatErrors(t *testing.T) {
	s := New(func() config.Config { return *config.Default() }, func(config.Config) error { return nil })
	s.token = "tok123"
	c := *config.Default()
	c.SSHHost = "1.2.3.4"
	c.AutoRestart = true
	c.Autostart = true

	html := s.render(c, "OK")

	if strings.Contains(html, "%!") {
		t.Fatalf("в шаблоне ошибка форматирования (%%!): несовпадение verb/args")
	}
	for _, want := range []string{
		`action="/save?t=tok123"`,
		`value="1.2.3.4"`,
		`name="auto_restart" checked`,
		`name="autostart" checked`,
		"Настройки сохранены",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("в выводе нет ожидаемого фрагмента: %q", want)
		}
	}
}
