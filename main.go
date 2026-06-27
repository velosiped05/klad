package main

import (
	"flag"
	"fmt"
	"os"

	"klad/tray"
)

const version = "1.0.1"

func main() {
	showVersion := flag.Bool("version", false, "Показать версию")
	showHelp := flag.Bool("help", false, "Показать справку")
	flag.Parse()

	if *showVersion {
		fmt.Println("Klad v" + version)
		return
	}

	if *showHelp {
		printHelp()
		return
	}

	app := tray.New(version)
	app.Run()
}

func printHelp() {
	fmt.Println(`Klad v` + version + ` - туннель для Claude AI

Использование:
  klad.exe              Запуск (иконка в трее)
  klad.exe --help       Справка
  klad.exe --version    Версия

Настройки:
  Меню в трее → «Настройки…» (открывается страница в браузере)
  Файл конфигурации: %APPDATA%\klad\config.json
  Журнал работы:    %APPDATA%\klad\klad.log

Как это работает (Self-hosted):
  - Укажите адрес VPS, пользователя и SSH-ключ в настройках
  - Программа сама поднимет SSH-туннель + локальный HTTP-прокси
  - На VPS ничего ставить не нужно

Требования:
  - VPS с Linux, доступный по SSH
  - SSH-ключ без пароля (id_tunnel / id_ed25519 / id_rsa в ~/.ssh)

Поддержка: https://github.com/velosiped05/klad`)
	os.Exit(0)
}
