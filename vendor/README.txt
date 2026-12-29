vendor/ -- исходные архивы Xbox-клиента и RCC (бинарники Roblox)

XboxClient2016.zip   UWP-клиент Roblox для Xbox One (сборка 2016, фронтенд)
RCCService.zip       RCCService -- игровой сервер, тот же, что нужен Radon'у (Server/)

Эти zip'ы -- локальный источник правды для setup-скриптов:
  xbox/setup-xbox.ps1   (Windows)
  xbox/setup-xbox.sh    (Linux/macOS)

Скрипты распаковывают их в Client/XboxClient/ и Server/ соответственно.
Папки Client/ и Server/ в git не попадают (это чужие бинарники Roblox),
а сами zip'ы (~180 МБ суммарно) тоже не коммитятся -- они слишком большие
для git-хостингов. Если zip'а нет, setup-скрипт сам скачает его из папки
ReleaseTesting на Google Drive:

  XboxClient2016.zip  https://drive.google.com/file/d/18SXEEWfnwz-qrPzHVNuiFDksfAlq6a1P/view
  RCCService.zip      https://drive.google.com/file/d/1KV34uejYQhIIHnAOUKbgvaiUwY17zSN6/view
  XboxClient2019.zip  https://drive.google.com/file/d/1G5Sb25cX3GWyFrbMkqFJloc85Fa3Jo8s/view  (не используется: фронтенд -- билд 2016)
