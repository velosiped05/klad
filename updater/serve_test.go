package updater

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Полная проверка клиента обновлений против настоящего HTTP-сервера,
// раздающего version.txt - так же, как это делал бы сервер 213.
func TestLatestVersionAndAvailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/klad/version.txt" {
			w.Write([]byte("1.2.0\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	// Текущая версия старее серверной -> обновление доступно.
	u := New("1.0.0", srv.URL+"/klad/")
	v, err := u.LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion: %v", err)
	}
	if v != "1.2.0" {
		t.Fatalf("версия = %q, ожидали 1.2.0", v)
	}
	if !u.Available(v) {
		t.Error("обновление должно быть доступно (1.0.0 < 1.2.0)")
	}

	// Текущая версия новее серверной -> обновления нет.
	u2 := New("2.0.0", srv.URL+"/klad/")
	if u2.Available(v) {
		t.Error("обновления быть не должно (2.0.0 > 1.2.0)")
	}
}

func TestLatestVersionErrors(t *testing.T) {
	if _, err := New("1.0.0", "").LatestVersion(); err == nil {
		t.Error("пустой URL должен давать ошибку")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r) // version.txt отсутствует
	}))
	defer srv.Close()
	if _, err := New("1.0.0", srv.URL+"/klad/").LatestVersion(); err == nil {
		t.Error("404 должен давать ошибку")
	}
}
