// aeza-balance - личный инструмент Александра для проверки баланса аккаунта Aeza.
// Не входит в klad.exe и не раздаётся пользователям: ключ персональный.
//
// API: GET https://core.aeza.net/api/accounts?current=1  (заголовок X-API-Key).
// Ключ создаётся в ЛК: https://my.aeza.net/settings/apikeys
//
// Где брать ключ (приоритет):
//  1. аргумент:           aeza-balance.exe <API_KEY>
//  2. файл:               %APPDATA%\klad\aeza_key.txt
//  3. переменная среды:   AEZA_API_KEY
//
// Флаги:
//  --raw   вывести весь JSON ответа (для разбора структуры).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const endpoint = "https://my.aeza.net/api/accounts/current"

func main() {
	raw := false
	var key string
	for _, a := range os.Args[1:] {
		switch a {
		case "--raw", "-raw", "/raw":
			raw = true
		case "-h", "--help", "/?":
			fmt.Println("aeza-balance [API_KEY] [--raw]")
			fmt.Println("ключ: аргумент | %APPDATA%\\klad\\aeza_key.txt | AEZA_API_KEY")
			pause()
			return
		default:
			if !strings.HasPrefix(a, "-") {
				key = strings.TrimSpace(a)
			}
		}
	}

	if key == "" {
		key = loadKey()
	}
	if key == "" {
		fmt.Println("Нет API-ключа.")
		fmt.Println("Создайте ключ: https://my.aeza.net/settings/apikeys")
		fmt.Printf("и положите его в файл: %s\n", keyPath())
		pause()
		return
	}

	body, err := fetch(key)
	if err != nil {
		fmt.Println("Ошибка запроса:", err)
		pause()
		return
	}

	if raw {
		var pretty any
		if json.Unmarshal(body, &pretty) == nil {
			out, _ := json.MarshalIndent(pretty, "", "  ")
			fmt.Println(string(out))
		} else {
			fmt.Println(string(body))
		}
		pause()
		return
	}

	render(body)
	pause()
}

func fetch(key string) ([]byte, error) {
	req, _ := http.NewRequest("GET", endpoint, nil)
	req.Header.Set("X-API-Key", key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{Proxy: nil}, // мимо HTTP_PROXY/туннеля
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return b, nil
}

// render показывает имя/почту аккаунта и все «денежные» поля, какие найдёт,
// не завязываясь на точные имена (структура API может меняться).
func render(body []byte) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		fmt.Println("Не разобрать ответ:", err)
		fmt.Println(string(body))
		return
	}

	acc := firstAccount(root)
	if acc == nil {
		fmt.Println("Аккаунт в ответе не найден. Запустите с --raw, чтобы увидеть структуру.")
		return
	}

	fmt.Println("================  Aeza  ================")
	if v := str(acc, "email"); v != "" {
		fmt.Println("Аккаунт:  ", v)
	}
	if v, ok := acc["id"].(float64); ok {
		fmt.Printf("ID (реф-код): %d\n", int64(v))
	}
	curr := str(acc, "currency")

	money := map[string]float64{}
	collectMoney(acc, "", money)
	if len(money) == 0 {
		fmt.Println("Денежных полей не найдено - смотрите --raw.")
		return
	}

	fmt.Println("---------------------------------------")
	keys := make([]string, 0, len(money))
	for k := range money {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return rankKey(keys[i]) < rankKey(keys[j]) })
	for _, k := range keys {
		fmt.Printf("%-22s %s\n", labelFor(k)+":", fmtMoney(money[k], curr))
	}
	fmt.Println("=======================================")
}

// firstAccount достаёт объект аккаунта из { data: { items:[...] } } / { items:[...] } / плоского объекта.
func firstAccount(root map[string]any) map[string]any {
	scan := root
	if d, ok := root["data"].(map[string]any); ok {
		scan = d
	}
	if items, ok := scan["items"].([]any); ok && len(items) > 0 {
		if m, ok := items[0].(map[string]any); ok {
			return m
		}
	}
	if _, ok := scan["balance"]; ok {
		return scan
	}
	// иногда current-аккаунт лежит прямо в data
	if _, ok := scan["email"]; ok {
		return scan
	}
	return nil
}

// collectMoney рекурсивно собирает числовые поля, чьё имя похоже на деньги.
func collectMoney(m map[string]any, prefix string, out map[string]float64) {
	for k, v := range m {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch val := v.(type) {
		case float64:
			if isMoneyKey(k) {
				out[full] = val
			}
		case map[string]any:
			collectMoney(val, full, out)
		}
	}
}

func isMoneyKey(k string) bool {
	k = strings.ToLower(k)
	for _, w := range []string{"balance", "bonus", "hold", "referr", "partner", "credit", "cashback", "reward", "income", "earn", "replenish", "withdraw"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

func rankKey(k string) int {
	k = strings.ToLower(k)
	switch {
	case k == "balance":
		return 0
	case strings.Contains(k, "withdraw"):
		return 1
	case strings.Contains(k, "bonus"):
		return 2
	case strings.Contains(k, "referr"), strings.Contains(k, "partner"):
		return 3
	case strings.Contains(k, "replenish"):
		return 4
	case strings.Contains(k, "hold"):
		return 5
	default:
		return 9
	}
}

func labelFor(k string) string {
	low := strings.ToLower(k)
	switch {
	case strings.Contains(low, "withdraw"):
		return "Доступно к выводу" // сюда капает партнёрский заработок
	case strings.Contains(low, "bonus"):
		return "Бонусы"
	case strings.Contains(low, "replenish"):
		return "Всего пополнено"
	case strings.Contains(low, "hold"):
		return "В холде"
	case strings.Contains(low, "referr"), strings.Contains(low, "partner"):
		return "Реферальные"
	case strings.Contains(low, "balance"):
		return "Баланс"
	default:
		return k
	}
}

// fmtMoney: Aeza хранит суммы в копейках (minor units). Делим на 100.
func fmtMoney(v float64, curr string) string {
	sym := map[string]string{"RUB": "₽", "RUR": "₽", "EUR": "€", "USD": "$"}[strings.ToUpper(curr)]
	if sym == "" {
		sym = curr
	}
	return strings.TrimSpace(fmt.Sprintf("%.2f %s", v/100.0, sym))
}

func str(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func keyPath() string {
	dir := os.Getenv("APPDATA")
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	return filepath.Join(dir, "klad", "aeza_key.txt")
}

func loadKey() string {
	if v := strings.TrimSpace(os.Getenv("AEZA_API_KEY")); v != "" {
		return v
	}
	b, err := os.ReadFile(keyPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func pause() {
	fmt.Print("\nНажмите Enter для выхода...")
	fmt.Scanln()
}
