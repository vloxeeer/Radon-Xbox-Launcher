# Xbox One клиент + Radon — запуск на Windows (UWP Dev Mode)

Эта папка собирает Radon (rbx2017) и Xbox One клиент Roblox в один репозиторий:
фронтендом выступает **Xbox One клиент (XboxClient2016)**, запущенный на обычном
PC с Windows 10/11 в Dev Mode, а бэкендом — веб‑сервер и RCCService из Radon.
Отдельного Electron‑лаунчера в этом сценарии не нужно: клиент сам ходит в
веб‑API, а Radon отдаёт ему джоин и хостит игры.

> Цель — **не** настоящая консоль Xbox One и **не** Win32‑клиент Radon.
> Xbox‑клиент — это UWP‑приложение (x64), его нельзя запустить через
> `RobloxPlayerBeta.exe --play ...`. Вместо этого UWP‑клиент перенаправляется
> на сервер Radon по DNS, и дальше всё идёт по тому же веб‑протоколу, что и у
> обычного клиента 2017 года.

## Установщик в один клик (рекомендуется)

Скачай архив, распакуй его — и просто **дважды кликни `RadonXbox.exe`**
(английское приложение в корне папки: откроется дашборд со статусами и
кнопками Install / Play / Stop). Нажми **Install** — установщик всё сделает
сам (спросит права администратора один раз). Тот же установщик можно запустить
и двойным кликом по `INSTALL-RadonXbox.bat`, если exe чем-то не устроил:

1. проверит Node.js и при отсутствии поставит LTS-версию через winget;
2. распакует Xbox-клиент и RCCService в `Client/` и `Server/`;
3. пропишет `roblox.com → 127.0.0.1` в hosts;
4. зарегистрирует Xbox-клиент как UWP-пакет, разрешит loopback и направит его
   BaseUrl на Radon;
5. создаст на рабочем столе ярлык **«Radon Xbox»** (и в меню Пуск — ещё и
   «Остановить Radon Xbox») и сразу запустит игру.

**Дальше каждый раз просто открывай ярлык «Radon Xbox»** — он сам поднимает
серверы Radon в свёрнутом окне, ждёт ответа и открывает Xbox-клиент уже на
Radon. Никаких окон PowerShell вручную, никакого `python dns-redirect.py`.

Нужно только заранее включить **Developer Mode** в Windows
(Параметры → Обновление и безопасность → Для разработчиков) — без него
UWP-пакет не зарегистрируется, установщик об этом предупредит и скажет
запустить его ещё раз после включения.

Полный откат настройки: `xbox\remove-radon-xbox.ps1` (останавливает серверы,
убирает записи из hosts, снимает регистрацию пакета и ярлыки).

Ручной путь ниже остаётся для тех, кто хочет всё контролировать самому
(свой DNS-сервер, `TargetIP` для игры с другого ПК и т.п.).

Для раздачи другим людям есть **однофайловый установщик** `RadonXbox-Setup.exe`:
он сам скачивает проект с опубликованного репозитория (GitHub), Xbox-клиент и
RCCService (релиз или Google Drive), ставит Node.js при необходимости и всё
настраивает. Как опубликовать репозиторий и вшить в установщик свой URL —
см. `PUBLISHING.md`.

## Как это работает

```
XboxClient.exe (UWP, Dev Mode)              Radon (этот репозиторий)
─────────────────────────────               ────────────────────────
api.roblox.com / auth.roblox.com  ──DNS──▶  *.roblox.com → 127.0.0.1
Game/PlaceLauncher.ashx                     Webserver/node (порт 80)
  ?request=RequestGame&placeId=…      ───▶    └─ clientPlaceLauncher:
                                                  { status:2, joinScriptUrl, … }
joinScriptUrl (game/join.php)       ───▶        └─ join.php → join‑скрипт с ip/port/sig
RCCService (Server/)  ◀── UDP/TCP ────────      хостит игру, клиент подключается сам
```

Ключевой факт: Xbox‑клиент обращается к **тому же** веб‑API, что и PC‑клиент 2017
года, — `Game/PlaceLauncher.ashx?request=RequestGame&placeId=…`. (Клиент добавляет
ещё параметр `gamerTag=…`, который сервер Radon просто игнорирует.) Этот эндпоинт в
Radon уже реализован (`clientPlaceLauncher` в `Webserver/node/lib/routes.js`), поэтому
как только трафик клиента попадает на Radon, он получает валидный джоин: сервер
поднимает RCC, если игра ещё не хостится, и возвращает `joinScriptUrl`,
`authenticationUrl` и `authenticationTicket`. Бинарный патч `XboxClient.exe` не нужен.

## Только серверы Radon (никакого публичного Roblox)

Xbox‑клиент в этой сборке **в принципе не может** попасть на настоящий сервер
Roblox — играть можно только на серверах Radon. Это обеспечивается тремя
вещами одновременно, и отключать их не стоит:

1. **DNS‑редирект по суффиксу.** `dns-redirect.py` отвечает IP‑адресом Radon
   на *любое* имя `*.roblox.com`, `*.robloxlabs.com`, `*.rbxcdn.com` (не только
   на список из конфига). Реальный Roblox по этим именам становится
   недостижим: все запросы клиента уходят на Radon.
2. **BaseUrl на Radon.** Клиент дополнительно прописан на
   `http://127.0.0.1:80/` (или IP Radon‑ПК), поэтому и API, и джоин идут
   только к Radon — даже если какой‑то запрос пошёл бы мимо DNS.
3. **PlaceLauncher отвечает только Radon.** Когда клиент выбирает игру и
   зовёт `Game/PlaceLauncher.ashx`, Radon (`chooseServer` в
   `Webserver/node/lib/launcherapi.js`) делает одно из двух:
   - отдаёт уже запущенный и зарегистрированный **Radon‑RCC** с местом
     (хостинг с ПК через `hostGame.bat`/лаунчер, либо always‑on сервер), или
   - если place есть в **библиотеке этого Radon‑сервера**, сам поднимает RCC
     и отвечает `status: 0` («Starting a server…»), клиент опрашивает снова;
   - для place, которого на Radon нет, возвращается `404 "This game is not
     online right now."` — **переключения на публичный сервер Roblox не
     существует**: Radon чужой сервер не знает и не умеет.

В join‑скрипте (`game/join.php`) клиент получает адрес именно Radon‑RCC
(`ip:port`, по которому он подключается напрямую). Итог: что бы клиент ни
выбрал в интерфейсе, играть он будет только на серверах, поднятых вашим
Radon.

### Чтобы нужная игра появилась у Xbox‑клиента

Сделайте игру доступной на Radon одним из способов, затем просто нажмите
Play в Xbox‑клиенте — он сам дёрнет PlaceLauncher:

- **Библиотека сервера:** place добавлен в библиотеку Radon (через сайт/
  лаунчер Radon) — при первом джойне Radon поднимет для неё RCC автоматически.
- **Хостинг с ПК:** хост запустил игру через Radon (`hostGame.bat` или
  «Host» в Electron‑лаунчере) — сервер зарегистрировался в Radon, и
  Xbox‑клиент подключится к нему по тому же placeId.
- **Always‑on:** `startServer.bat` держит place (`Server/content/place.rbxlx`)
  постоянно запущенным.

Если игра на Radon не запущена и не числится в библиотеке, клиент честно
получит «This game is not online right now» — это не баг, а гарантия, что
чужие серверы не подмешаются.

## Требования

- Windows 10/11, включён **Developer Mode**
  (Параметры → Обновление и безопасность → Для разработчиков → Режим разработчика).
- PowerShell от администратора для регистрации пакета и loopback‑exemption.
- Node.js для веб‑сервера Radon (как в обычном Radon) и свободный порт 80
  (если занят UwAmp/Apache — `killWeb.bat`).
- Xbox‑клиент и RCC подтянутся из `vendor/` автоматически (см. ниже).

## Быстрый старт

Всё делается из корня репозитория, в PowerShell **от администратора**:

```powershell
# 1) Распаковать Xbox‑клиент и RCC из vendor/
#    vendor/XboxClient2016.zip -> Client/XboxClient/
#    vendor/RCCService.zip     -> Server/   (RCCService.exe в корне Server/)
.\xbox\setup-xbox.ps1

# 2) Поднять веб‑сервер Radon и игровой сервер (как в обычном Radon)
.\start-web.ps1          # веб: http://127.0.0.1/  (порт 80)
# в другом окне:
.\startServer.bat        # игровой сервер; RCC‑патчи применяет launch-server.ps1 сам

# 3) Перенаправить клиента на Radon (основной путь — DNS, см. ниже)
python xbox\dns-redirect.py
#    …и указать DNS этого ПК на 127.0.0.1 (или hosts‑файл: .\xbox\setup-hosts.ps1)

# 4) Зарегистрировать UWP‑пакет, разрешить loopback и прописать BaseUrl на Radon
.\xbox\install-xbox-client.ps1

# 5) Запустить клиент
.\xbox\launch-xbox.ps1
```

Дальше в клиенте выбирайте игру как обычно: клиент вызовет PlaceLauncher, Radon
поднимет RCC при необходимости и вернёт join‑скрипт.

На Linux/macOS распаковка та же: `./xbox/setup-xbox.sh` (клиент при этом всё равно
запускается только на Windows — UWP‑приложение).

## Как клиент находит Radon: три пути

Выбранный основной путь — **DNS‑редирект**. Есть ещё два запасных; на практике их
часто комбинируют (DNS + BaseUrl надёжнее всего).

| Путь | Что делает | Плюсы / минусы |
|---|---|---|
| **A. DNS** (`xbox/dns-redirect.py`) | Отвечает на запросы `*.roblox.com`, `*.robloxlabs.com`, `*.rbxcdn.com` IP‑адресом Radon (`127.0.0.1`), остальное форвардит на 8.8.8.8/1.1.1.1 | Прозрачно для клиента, работает без правки конфигов клиента. Минус: `api.roblox.com`/`auth.roblox.com` — это HTTPS, и при чисто DNS‑пути клиент может упереться в проверку сертификата (см. ниже). |
| **B. Hosts‑файл** (`xbox/setup-hosts.ps1`) | Те же имена → `127.0.0.1` в `C:\Windows\System32\drivers\etc\hosts` | Просто, без своего DNS‑сервера. Тот же HTTPS‑минус. |
| **C. BaseUrl** (`install-xbox-client.ps1`, по умолчанию включён) | Прописывает `"BaseUrl": "http://127.0.0.1:80/"` в `ClientSettings/ClientAppSettings.json` клиента | Клиент ходит на Radon по HTTP с самого начала — **HTTPS‑проблема исчезает**. Надёжный запасной (а по факту — основной страховочный) путь. |

### Про HTTPS — честно

`api.roblox.com` и `auth.roblox.com` клиент дёргает по HTTPS. Если имя резолвится
(по DNS или hosts) на Radon, Radon отдаст свой сертификат — а клиент может такой
не принять. Поэтому рабочий рецепт: **DNS (A) + BaseUrl (C)**. BaseUrl заставляет
клиент ходить на Radon по HTTP и пропускает HTTPS‑хосты мимо. Если у вас есть свой
валидный сертификат для этих имён и Radon слушает 443 (`LEGACY_WEB_HOSTS` /
`httpsPort` в `config/server.json`), DNS‑путь заработает и без BaseUrl —
`-NoBaseUrl` в `install-xbox-client.ps1` оставляет клиентские значения как есть.

Альтернативный конфиг, который понимает клиент, — join‑конфиг вида
`{ "BaseUrl": "http://127.0.0.1:80/" }` (готовый файл: `xbox/join.lua`).
Сервер Radon может раздавать такой же с `/xbox/join.lua` — для этого подключите
`xbox/xbox-routes.js` одной строкой в `Webserver/node/server.js` сразу после
`require('./lib/routes')` (см. комментарий в файле). Это необязательно: джоин и без
этого работает через штатный PlaceLauncher.

### Loopback‑exemption (обязательно для localhost)

UWP‑приложения изолированы от loopback: без exemption клиент не достучится до
`127.0.0.1`. `install-xbox-client.ps1` делает это сам:

```
CheckNetIsolation LoopbackExempt -a -n=roblox_6nk717fhb5z8t
```

(Family name пакета детектируется автоматически; `roblox_6nk717fhb5z8t` — значение
из оригинального revived‑клиента.)

## Файлы в папке `xbox/`

| Файл | Что делает |
|---|---|
| `RadonXbox.exe` (корень репозитория) | Английское приложение: дашборд (Install / Play / Stop / Remove + статусы) и режимы `--play`, `--stop`, `--install`, `--remove`, `--status` для ярлыков. Исходник — `xbox/app/main.go` (Go, только стандартная библиотека; сборка: `GOOS=windows go build`). |
| `setup-xbox.ps1` / `setup-xbox.sh` | Распаковывает `vendor/*.zip` в `Client/XboxClient/` и `Server/`; если zip'а нет — скачивает с Google Drive. |
| `install-xbox-client.ps1` | Регистрирует loose AppX (`Add-AppxPackage -Register … -DisableDevelopmentMode`), делает loopback‑exempt, прописывает BaseUrl на Radon. |
| `launch-xbox.ps1` | Запускает зарегистрированный клиент (`roblox!RobloxClient0`). |
| `dns-redirect.py` + `dns-config.json` | Минимальный DNS‑сервер (только stdlib): `*.roblox.com` → Radon, остальное — upstream. Порт 53, нужны права root/admin. |
| `setup-hosts.ps1` | Альтернатива DNS: записи в hosts‑файл (с `-Remove` — откат). |
| `xbox-routes.js` | Опциональное расширение веб‑сервера Radon: `/xbox/join.lua` (BaseUrl‑конфиг) и `/xbox/status`. Штатный джоин не меняет. |
| `join.lua` | Готовый join‑конфиг `{ "BaseUrl": "http://127.0.0.1:80/" }` для клиента. |

`vendor/` — исходные архивы: `XboxClient2016.zip` (фронтенд) и `RCCService.zip`
(игровой сервер Radon). Это ~180 МБ бинарников Roblox, поэтому в git они не
коммитятся; `setup-xbox` скачает их при отсутствии. Прямые ссылки и id файлов
Drive — в `vendor/README.txt`.

## Проверка, что всё живо

```powershell
# веб‑сервер Radon отвечает, мост смонтирован (если подключён xbox-routes.js):
curl http://127.0.0.1/xbox/status
# DNS‑редирект работает (ответ должен быть 127.0.0.1):
nslookup api.roblox.com 127.0.0.1
```

## Если не работает

| Симптом | Что проверить |
|---|---|
| Клиент не достукивается до сервера на том же ПК | Сделан ли loopback‑exempt (шаг 4)? Не блокирует ли файрвол порт 80? Поднят ли `start-web.ps1`? |
| Ошибки сертификата / HTTPS‑хосты не грузятся | Включите BaseUrl‑путь (C) — он по умолчанию включён в `install-xbox-client.ps1`. Чистый DNS без BaseUrl для HTTPS‑хостов может не заработать. |
| Игра «Starting a server…» бесконечно | Поднят ли игровой сервер (`startServer.bat`)? RCC‑патчи в памяти применяет `launch-server.ps1` автоматически — не трогайте `Server/RCCService.exe` руками, на диске он не патчится. |
| Порт 80 занят | Остановите UwAmp/Apache (`killWeb.bat`) или смените порт в `config/server.json`. |
| Клиент на другой машине не видит Radon | DNS/hosts должны указывать на IP Radon‑ПК, а не на 127.0.0.1; BaseUrl в этом случае — `http://<IP Radon>:80/`, и loopback‑exempt нужен только при localhost‑сценарии. |

## Границы этого решения

- Запуск — **только PC с Windows 10/11 (Dev Mode)**. Настоящая консоль Xbox One
  вне области: для неё нужен Dev Mode на консоли и свой механизм доставки, а
  редирект по DNS там делается на роутере — сам скрипт `dns-redirect.py` при этом
  пригоден, но регистрация пакета другая.
- `XboxClient2019.zip` в поставке есть на Drive, но фронтендом выбран билд **2016**
  (тот, с которым проверен этот мост).
- Бинарный код `XboxClient.exe` не патчится: интеграция — конфиги + DNS + штатный
  веб‑API Radon.
- Автор исходного Xbox‑клиента — Wega; клиент ставится «loose»‑регистрацией
  `Add-AppxPackage -Register AppxManifest.xml`, подписанного `.appx` не требуется.
