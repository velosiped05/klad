# Шаблоны для продвижения (комментарии, чаты, посты)

> Правило №1: не спамить голой ссылкой. Сначала польза, ссылка — в контексте, как один из вариантов. Один развёрнутый ответ в нужном месте стоит сотни разосланных ссылок. Иначе — бан и репутация спамера.

---

## Telegram-чаты (нейросети, ИИ-разработка, Cursor, vibe-coding)

**Когда кто-то спрашивает «как подключить Claude / claude api из РФ»:**

> Самый чистый способ — поднять туннель через свой дешёвый VPS, а не гонять трафик через чужие прокси. Я для этого пользуюсь Klad: иконка в трее, сама поднимает SSH-туннель к серверу и даёт локальный прокси `127.0.0.1:8118` — Cursor/Claude Code сразу видят. На сервере ставить ничего не надо, настройка минут на 10. Код открытый: github.com/ВАШ_АККАУНТ/klad

**Короткий вариант (если просят «без воды»):**

> Свой VPS (~300 ₽/мес) + Klad (трей-туннель, github.com/ВАШ_АККАУНТ/klad). Всё через твой сервер, без чужих посредников.

---

## Reddit (r/ClaudeAI, r/cursor, r/LocalLLaMA)

**Тема вроде «How to use Claude API from Russia / blocked region»:**

> Cleanest setup I found: route through your own cheap VPS instead of a shared proxy. I use a small Windows tray app (Klad) that brings up an SSH tunnel to the server and exposes a local HTTP proxy at 127.0.0.1:8118 — Cursor / Claude Code pick it up directly. Nothing to install on the server, ~10 min setup, open source: github.com/ВАШ_АККАУНТ/klad
>
> Any cheap EU VPS works (1 vCPU / 1 GB is plenty, AI traffic is tiny).

---

## GitHub — описание репозитория (About)

> Tiny Windows tray app that tunnels Claude AI (api.anthropic.com) through your own VPS. Private SSH tunnel + local HTTP proxy. No installation, ~2.6 MB.

**Topics:** `claude` `anthropic` `proxy` `ssh-tunnel` `cursor` `windows` `tray` `vpn-alternative`

---

## Описание релиза (GitHub Releases)

> **Klad v1.0.1**
>
> Доступ к Claude AI из России через ваш собственный VPS. Иконка в трее, без установки.
>
> - Скачайте `klad.exe`, запустите, укажите адрес VPS в настройках.
> - Подробности и инструкция — в [README](../../).
>
> 🛡 Проверка на VirusTotal: ВСТАВИТЬ_ССЫЛКУ
> 📦 Размер ~2.6 МБ • Windows x64

---

## YouTube (если будет видео) — название и описание

**Название:** Claude AI в России за 10 минут — через свой VPS (без VPN-подписок)

**Описание:**
> Показываю, как подключить Claude / Cursor / Claude Code из России через собственный дешёвый сервер. Без чужих прокси и подписок.
> Klad (open source): github.com/ВАШ_АККАУНТ/klad
> VPS, который использую: aeza.net/?ref=ВАШ_КОД

---

## Что НЕ делать

- ❌ Не кидать ссылку без объяснения и не в тему.
- ❌ Не постить один и тот же текст копипастой в 20 чатов за час (это палится и банится).
- ❌ Не выдавать себя за «независимого пользователя», если спросят прямо — лучше честно «я автор».
- ✅ Отвечать живо, по делу, вести на README/репозиторий (а не на голый .exe — к нему нет доверия).
