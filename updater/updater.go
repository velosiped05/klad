// Package updater проверяет и применяет обновления, раздаваемые по HTTP
// с собственного сервера (self-hosted). В папке на сервере должны лежать:
//   - version.txt  - одна строка с номером версии (например 1.0.1)
//   - klad.exe     - свежий бинарник
package updater

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Updater struct {
	currentVersion string
	baseURL        string
	client         *http.Client
}

func New(version, baseURL string) *Updater {
	return &Updater{
		currentVersion: version,
		baseURL:        baseURL,
		// Обновления тянем НАПРЯМУЮ, в обход системного прокси (HTTP_PROXY),
		// иначе запрос уходит в SSH-бридж туннеля, который умеет только HTTPS.
		client: &http.Client{
			Timeout:   20 * time.Second,
			Transport: &http.Transport{Proxy: nil},
		},
	}
}

func (u *Updater) SetBaseURL(s string) { u.baseURL = s }

// LatestVersion читает version.txt с сервера и возвращает номер версии.
func (u *Updater) LatestVersion() (string, error) {
	if u.baseURL == "" {
		return "", fmt.Errorf("адрес обновлений не задан")
	}
	resp, err := u.client.Get(u.baseURL + "version.txt")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("сервер ответил %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(data))
	if v == "" {
		return "", fmt.Errorf("пустой version.txt")
	}
	return v, nil
}

// Available сообщает, новее ли версия на сервере, чем текущая.
func (u *Updater) Available(remote string) bool {
	return compareSemver(remote, u.currentVersion) > 0
}

// DownloadAndApply качает klad.exe с сервера и заменяет текущий бинарник.
// Возвращает путь нового exe (тот же, что и у текущего) для перезапуска.
func (u *Updater) DownloadAndApply() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}

	resp, err := u.client.Get(u.baseURL + "klad.exe")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("сервер ответил %d при скачивании", resp.StatusCode)
	}

	// Скачиваем рядом с текущим exe, затем атомарно подменяем.
	newPath := self + ".new"
	out, err := os.Create(newPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(newPath)
		return "", err
	}
	out.Close()

	// На Windows запущенный exe нельзя удалить, но можно переименовать.
	old := self + ".old"
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		os.Remove(newPath)
		return "", fmt.Errorf("не могу освободить текущий файл: %w", err)
	}
	if err := os.Rename(newPath, self); err != nil {
		os.Rename(old, self) // откат
		return "", fmt.Errorf("не могу установить обновление: %w", err)
	}
	os.Remove(old)
	return self, nil
}

// compareSemver сравнивает версии покомпонентно (1.10.0 > 1.9.0),
// а не лексикографически. Возвращает 1, 0 или -1.
func compareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i] // отбрасываем pre-release/build-метку
	}
	var out [3]int
	for i, part := range strings.SplitN(v, ".", 3) {
		if i > 2 {
			break
		}
		n, _ := strconv.Atoi(strings.TrimSpace(part))
		out[i] = n
	}
	return out
}
