package tray

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"klad/autostart"
	"klad/config"
	"klad/monitor"
	"klad/proxy"
	"klad/tunnel"
	"klad/updater"
	"klad/webui"

	"github.com/getlantern/systray"
)

type App struct {
	version  string
	settings *webui.Server
	upd      *updater.Updater

	// refresh просит event-loop немедленно опросить статус и перейти
	// в режим частых проверок (после старта/настроек/ручного запуска).
	refresh chan struct{}

	// mu защищает изменяемое состояние, доступное из нескольких горутин.
	mu         sync.Mutex
	cfg        config.Config
	mon        *monitor.Checker
	tun        *tunnel.Tunnel
	br         *proxy.Bridge
	enabled    bool
	restarting bool

	// notice - временный текст для подсказки иконки (показывается при наведении).
	notice      string
	noticeUntil time.Time
	// доступность обновления (ставит ежедневная фоновая проверка).
	updateAvailable bool
	updateVer       string

	// okPrev принадлежит исключительно event-loop'у (без блокировки).
	okPrev bool
}

// setNotice кладёт временное сообщение в подсказку иконки (видно при наведении)
// и будит event-loop, чтобы оно отобразилось сразу.
func (a *App) setNotice(text string, d time.Duration) {
	a.mu.Lock()
	a.notice = text
	a.noticeUntil = time.Now().Add(d)
	a.mu.Unlock()
	a.requestRefresh()
}

// flash показывает сообщение и в подсказке иконки, и собственным всплывающим
// окном у трея (само появляется и гаснет, не системный toast).
func (a *App) flash(text string, d time.Duration) {
	a.setNotice(text, d)
	ShowPopup(text)
}

func New(version string) *App {
	cfg := config.Load()
	a := &App{
		version: version,
		cfg:     *cfg,
		mon:     monitor.New(cfg.SocksPort, cfg.BridgePort, cfg.ProxyTarget),
		upd:     updater.New(version, cfg.UpdateURL),
		refresh: make(chan struct{}, 1),
		enabled: true,
		okPrev:  false,
	}
	a.settings = webui.New(a.snapshot, a.applyConfig)
	return a
}

// requestRefresh неблокирующе будит event-loop для быстрой проверки статуса.
func (a *App) requestRefresh() {
	select {
	case a.refresh <- struct{}{}:
	default:
	}
}

func (a *App) Run() {
	setupLogging()
	// Подчищаем старый бинарник, оставшийся после самообновления.
	if self, err := os.Executable(); err == nil {
		os.Remove(self + ".old")
	}
	systray.Run(a.onReady, a.onExit)
}

// -- вспомогательное состояние -----------------------------------------------

func (a *App) snapshot() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *App) monitorChecker() *monitor.Checker {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mon
}

func (a *App) isEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.enabled
}

func (a *App) isConfigured() bool {
	c := a.snapshot()
	return c.Validate() == nil
}

// -- жизненный цикл трея ------------------------------------------------------

func (a *App) onReady() {
	setIcon(true)
	systray.SetTitle("Klad")
	systray.SetTooltip("Klad - туннель для Claude")

	mStatus := systray.AddMenuItem("Состояние: проверяю…", "Состояние туннеля и версия")
	systray.AddSeparator()
	mToggle := systray.AddMenuItem("Остановить", "Включить или выключить туннель")
	mSettings := systray.AddMenuItem("Настройки…", "Открыть страницу настроек")
	mUpdate := systray.AddMenuItem("Проверить обновления", "Проверить новую версию")
	systray.AddSeparator()
	mVPS := systray.AddMenuItem("Арендовать VPS (Aeza)", "Сервер для туннеля")
	// Кнопку доната показываем только если ссылка задана - не держим нерабочих пунктов.
	var supportCh <-chan struct{}
	if a.snapshot().SupportURL != "" {
		mSupport := systray.AddMenuItem("💛 Поддержать автора", "Поддержать разработку")
		supportCh = mSupport.ClickedCh
	}
	systray.AddSeparator()
	mExit := systray.AddMenuItem("Выход", "Закрыть Klad")

	// Первый запуск без настроек - подсказываем и открываем форму.
	if !a.isConfigured() {
		a.flash("Не настроено - укажите адрес VPS в настройках", 12*time.Second)
		go a.settings.Open()
	} else {
		go a.restart(false, false)
	}

	// Фоновая проверка обновлений: один раз вскоре после старта и далее раз в сутки.
	go func() {
		time.Sleep(20 * time.Second)
		a.checkUpdateSilent()
	}()
	daily := time.NewTicker(24 * time.Hour)
	defer daily.Stop()

	// Сразу заполняем строку статуса, не дожидаясь первого тика.
	a.tick(mStatus, mToggle, mUpdate)

	// Первые ~20 секунд опрашиваем статус часто (каждые 2 c), чтобы «Подключено»
	// загоралось сразу после поднятия туннеля, а не через полный интервал.
	const fastInterval = 2 * time.Second
	fastTicksLeft := 10

	ticker := time.NewTicker(fastInterval)
	defer ticker.Stop()

	// enterFast возвращает частый режим проверок (старт, ручной запуск, новые настройки).
	enterFast := func() {
		fastTicksLeft = 10
		ticker.Reset(fastInterval)
		a.tick(mStatus, mToggle, mUpdate)
	}

	for {
		select {
		case <-ticker.C:
			a.tick(mStatus, mToggle, mUpdate)
			if fastTicksLeft > 0 {
				fastTicksLeft--
				if fastTicksLeft == 0 {
					ticker.Reset(a.checkInterval()) // вернуться к обычному интервалу
				}
			}

		case <-daily.C:
			go a.checkUpdateSilent()

		case <-a.refresh:
			enterFast()

		case <-mToggle.ClickedCh:
			if a.isEnabled() {
				a.setEnabled(false)
				a.stopServices()
				a.flash("Туннель остановлен", 6*time.Second)
			} else {
				a.setEnabled(true)
				a.flash("Запускаю туннель…", 6*time.Second)
				go a.restart(false, false)
			}
			enterFast()

		case <-mSettings.ClickedCh:
			if err := a.settings.Open(); err != nil {
				a.flash("Не удалось открыть настройки: "+err.Error(), 8*time.Second)
			}

		case <-mUpdate.ClickedCh:
			go a.checkUpdate()

		case <-mVPS.ClickedCh:
			a.openLink(a.snapshot().VPSRefURL)

		case <-supportCh:
			a.openLink(a.snapshot().SupportURL)

		case <-mExit.ClickedCh:
			systray.Quit()
			return
		}
	}
}

func (a *App) tick(mStatus, mToggle, mUpdate *systray.MenuItem) {
	enabled := a.isEnabled()
	mToggle.SetTitle(toggleTitle(enabled))

	a.mu.Lock()
	notice := a.notice
	noticeUntil := a.noticeUntil
	upAvail := a.updateAvailable
	upVer := a.updateVer
	a.mu.Unlock()

	if upAvail {
		mUpdate.SetTitle("Обновить до v" + upVer)
	} else {
		mUpdate.SetTitle("Проверить обновления")
	}

	var statusLine, tip string

	switch {
	case !a.isConfigured():
		setIcon(false)
		statusLine = "Состояние: не настроено"
		tip = "откройте «Настройки…» и укажите VPS"
		a.okPrev = false

	case !enabled:
		setIcon(false)
		statusLine = "Состояние: выключено"
		tip = "выключено (нажмите «Запустить»)"
		a.okPrev = false

	default:
		tunOK, brOK := a.monitorChecker().CheckAll()
		ok := tunOK && brOK
		setIcon(ok)
		if ok {
			statusLine = "Состояние: подключено ✓"
		} else {
			statusLine = "Состояние: нет связи"
		}
		tip = fmt.Sprintf("Туннель: %s | Бридж: %s", statusText(tunOK), statusText(brOK))

		// Всплывающее окошко только на смене состояния (без спама на каждом тике).
		switch {
		case ok && !a.okPrev:
			a.flash("Подключено к VPS", 5*time.Second)
		case !ok && a.okPrev:
			a.flash("Связь потеряна, переподключаюсь…", 6*time.Second)
		}

		if !ok {
			c := a.snapshot()
			if c.AutoRestart {
				go a.restart(tunOK, brOK)
			}
		}
		a.okPrev = ok
	}

	mStatus.SetTitle(statusLine + "   ·   v" + a.version)

	// Подсказка иконки (видна при наведении): временное сообщение важнее всего,
	// затем отметка о доступном обновлении, затем обычный статус.
	switch {
	case notice != "" && time.Now().Before(noticeUntil):
		systray.SetTooltip("Klad - " + notice)
	case upAvail:
		systray.SetTooltip("Klad - " + tip + " • обновление v" + upVer)
	default:
		systray.SetTooltip("Klad - " + tip)
	}
}

// -- управление сервисами -----------------------------------------------------

func (a *App) setEnabled(v bool) {
	a.mu.Lock()
	a.enabled = v
	a.mu.Unlock()
}

// restart поднимает недостающие сервисы. Перед пересозданием туннеля корректно
// закрывает старый (иначе порт SOCKS останется занят). Защищён от параллельных
// вызовов флагом restarting.
func (a *App) restart(tunOK, brOK bool) {
	a.mu.Lock()
	if a.restarting || !a.enabled {
		a.mu.Unlock()
		return
	}
	a.restarting = true
	cfg := a.cfg
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.restarting = false
		a.mu.Unlock()
	}()

	if cfg.Mode != "self" {
		log.Println("режим cloud пока не реализован")
		return
	}

	if !brOK {
		a.mu.Lock()
		if a.br != nil {
			a.br.Stop()
		}
		a.br = proxy.New(cfg.BridgeAddr(), cfg.SocksAddr(), cfg.ProxyTarget)
		br := a.br
		a.mu.Unlock()
		if err := br.Start(); err != nil {
			log.Printf("ошибка запуска бриджа: %v", err)
		} else {
			log.Println("бридж запущен на", cfg.BridgeAddr())
		}
	}

	if !tunOK {
		a.mu.Lock()
		if a.tun != nil {
			a.tun.Stop()
			a.tun = nil
		}
		a.mu.Unlock()

		t, err := tunnel.New(cfg.SSHHost, cfg.SSHPort, cfg.SSHUser, cfg.SSHKeyPath)
		if err != nil {
			log.Printf("ошибка инициализации туннеля: %v", err)
			return
		}
		if err := t.Start(cfg.SocksPort); err != nil {
			log.Printf("ошибка запуска туннеля: %v", err)
			return
		}
		a.mu.Lock()
		a.tun = t
		a.mu.Unlock()
		log.Println("туннель запущен →", cfg.SSHHost)
	}
}

func (a *App) stopServices() {
	a.mu.Lock()
	tun := a.tun
	br := a.br
	a.tun = nil
	a.br = nil
	a.mu.Unlock()

	if tun != nil {
		tun.Stop()
		log.Println("туннель остановлен")
	}
	if br != nil {
		br.Stop()
		log.Println("бридж остановлен")
	}
}

// applyConfig вызывается из веб-формы настроек: валидирует, сохраняет на диск,
// применяет автозапуск и перезапускает сервисы с новыми параметрами.
func (a *App) applyConfig(newCfg config.Config) error {
	if err := newCfg.Validate(); err != nil {
		return err
	}
	if err := newCfg.Save(); err != nil {
		return fmt.Errorf("не удалось сохранить: %w", err)
	}
	if err := autostart.Set(newCfg.Autostart); err != nil {
		log.Printf("автозапуск: %v", err)
	}

	a.mu.Lock()
	a.cfg = newCfg
	a.mon = monitor.New(newCfg.SocksPort, newCfg.BridgePort, newCfg.ProxyTarget)
	a.enabled = true
	a.mu.Unlock()

	a.stopServices()
	go a.restart(false, false)
	a.requestRefresh() // мгновенно обновить статус и войти в частый режим
	log.Println("настройки применены")
	return nil
}

// -- обновления ---------------------------------------------------------------

// checkUpdate - ручная проверка (по клику меню). Обратная связь идёт в подсказку
// иконки (видно при наведении). При наличии новой версии сразу обновляет.
func (a *App) checkUpdate() {
	a.upd.SetBaseURL(a.snapshot().UpdateURL)
	a.flash("Проверяю обновления…", 10*time.Second)

	remote, err := a.upd.LatestVersion()
	if err != nil {
		a.flash("Обновления недоступны: "+err.Error(), 8*time.Second)
		return
	}
	if !a.upd.Available(remote) {
		a.mu.Lock()
		a.updateAvailable = false
		a.mu.Unlock()
		a.flash("Установлена последняя версия (v"+a.version+")", 8*time.Second)
		return
	}

	a.flash("Доступна v"+remote+". Скачиваю…", 30*time.Second)
	if _, err := a.upd.DownloadAndApply(); err != nil {
		a.flash("Ошибка обновления: "+err.Error(), 8*time.Second)
		return
	}
	a.flash("Обновление установлено. Перезапускаю…", 5*time.Second)
	time.Sleep(2500 * time.Millisecond)
	a.relaunch()
}

// checkUpdateSilent - фоновая проверка (раз в сутки). Ничего не качает и не
// перезапускает: только отмечает, что доступна новая версия. Тогда пункт меню
// становится «Обновить до v…», а в подсказке появляется отметка.
func (a *App) checkUpdateSilent() {
	a.upd.SetBaseURL(a.snapshot().UpdateURL)
	remote, err := a.upd.LatestVersion()
	if err != nil {
		log.Printf("фоновая проверка обновлений: %v", err)
		return
	}
	avail := a.upd.Available(remote)
	a.mu.Lock()
	a.updateAvailable = avail
	a.updateVer = remote
	a.mu.Unlock()
	if avail {
		log.Printf("доступна новая версия: v%s", remote)
		a.requestRefresh()
		a.flash("Доступна новая версия v"+remote+". Меню → «Обновить до v"+remote+"»", 12*time.Second)
	}
}

// openLink открывает URL в браузере по умолчанию (реф-ссылка, донаты).
func (a *App) openLink(url string) {
	if url == "" {
		a.setNotice("ссылка пока не настроена", 5*time.Second)
		return
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// relaunch останавливает сервисы, запускает обновлённый exe и завершает текущий.
func (a *App) relaunch() {
	a.stopServices()
	exe, err := os.Executable()
	if err == nil {
		exec.Command(exe).Start()
	}
	os.Exit(0)
}

// -- утилиты ------------------------------------------------------------------

func (a *App) onExit() {
	a.stopServices()
}

func (a *App) checkInterval() time.Duration {
	c := a.snapshot()
	if c.CheckInterval < 5 {
		return 30 * time.Second
	}
	return time.Duration(c.CheckInterval) * time.Second
}

func setIcon(ok bool) {
	if ok && iconGreen != nil {
		systray.SetIcon(iconGreen)
	} else if !ok && iconRed != nil {
		systray.SetIcon(iconRed)
	}
}

func toggleTitle(enabled bool) string {
	if enabled {
		return "Остановить"
	}
	return "Запустить"
}

func statusText(ok bool) string {
	if ok {
		return "OK"
	}
	return "НЕТ"
}

func setupLogging() {
	dir := config.ConfigDir()
	logPath := filepath.Join(dir, "klad.log")
	// Не даём логу расти бесконечно.
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 512*1024 {
		os.Remove(logPath)
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.Ldate | log.Ltime)
	log.Println("---- Klad запущен ----")
}
