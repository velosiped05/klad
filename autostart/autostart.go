package autostart

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	appName = "Klad"
)

// Enabled сообщает, прописан ли автозапуск в реестре HKCU\...\Run.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(appName)
	if err != nil {
		return false
	}
	exe, _ := os.Executable()
	return v != "" && (exe == "" || pathEqual(v, exe))
}

// Set включает или выключает автозапуск текущего exe вместе с Windows.
func Set(enable bool) error {
	if !enable {
		return Disable()
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(appName, `"`+exe+`"`)
}

// Disable удаляет запись автозапуска.
func Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	err = k.DeleteValue(appName)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}

func pathEqual(a, b string) bool {
	norm := func(s string) string {
		s = trimQuotes(s)
		return s
	}
	return equalFold(norm(a), norm(b))
}

func trimQuotes(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca == '/' {
			ca = '\\'
		}
		if cb == '/' {
			cb = '\\'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
