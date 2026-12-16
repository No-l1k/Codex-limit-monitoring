# ROMUL · Обновление уже работающего Limit Monitor

Обновляется только сервер со встроенной панелью. Ранее подключённые агенты продолжают работать без переустановки и новых приглашений.

**Сохранить текущие DB, LISTEN, ORIGIN, HTTPS, порт 8443 и рабочий каталог. Не выполнять команду owner** — она заменит ссылку администратора. База совместима. Не запускайте вторую копию приложения поверх той же базы.

## 1. Подготовка

Поместите присланный romul.tar.gz в домашнюю папку. Выполняйте команды в одной сессии Bash по блокам. При ошибке остановитесь. Распакуйте в отдельный временный каталог.

~~~bash
STAGE=$(mktemp -d)
tar -xzf "$HOME/romul.tar.gz" -C "$STAGE"
file "$STAGE/bin/limit"
systemctl list-units --type=service --all | grep -i limit || true
~~~

Ожидается ELF x86-64. Выберите только свой способ запуска. Если использовали systemd, следуйте разделу 2. Для Docker Compose переходите к разделу 3.

## 2. Если приложение запущено через systemd

Вместо limit-monitor.service подставьте имя существующего сервиса. Проверьте путь процесса, рабочий каталог и параметры базы локально. Не публикуйте содержимое файлов конфигурации.

~~~bash
UNIT=limit-monitor.service
sudo systemctl show "$UNIT" -p MainPID -p ExecStart -p WorkingDirectory -p EnvironmentFiles
PID=$(sudo systemctl show "$UNIT" -p MainPID --value)
sudo readlink -f "/proc/$PID/exe"
sudo readlink -f "/proc/$PID/cwd"
sudo ls -l "/proc/$PID/fd/" | grep -E 'sqlite|\.db' || true
~~~

Ниже приведены **примеры путей**. Замените BIN на путь исполняемого файла из ExecStart и DBFILE на полный путь к открытой базе. Если DB не задана, это limit.db в рабочем каталоге процесса. Не указывайте файлы с суффиксами -wal или -shm как основную базу. Проверьте оба пути до остановки.

~~~bash
BIN=/opt/limit-monitor/bin/limit
DBFILE=/var/lib/limit-monitor/limit.db
sudo ls -lh "$BIN" "$DBFILE"
BACKUP=$(sudo mktemp -d /var/backups/limit-monitor.XXXXXXXX)
echo "$BACKUP"
~~~

Сохраните выведенный путь для отката. Этот блок предназначен для обычного исполняемого файла без символьных ссылок. При ошибке до замены запустите старый сервис командой sudo systemctl start "$UNIT".

~~~bash
(
  set -eu
  sudo test -f "$BIN"
  sudo test ! -L "$BIN"
  sudo test -s "$DBFILE"
  sudo cp -a "$BIN" "$BACKUP/limit.old"
  sudo systemctl stop "$UNIT"
  sudo cp -a "$DBFILE" "$BACKUP/"
  for suffix in -wal -shm; do
    if sudo test -f "$DBFILE$suffix"; then
      sudo cp -a "$DBFILE$suffix" "$BACKUP/"
    fi
  done
  NEW=$(sudo mktemp "$BIN.new.XXXXXXXX")
  sudo cp "$STAGE/bin/limit" "$NEW"
  sudo chown --reference="$BIN" "$NEW"
  sudo chmod --reference="$BIN" "$NEW"
  sudo mv -T "$NEW" "$BIN"
  sudo systemctl start "$UNIT"
  sudo systemctl is-active "$UNIT"
)
~~~

Затем выполните раздел 4. При проблемах смотрите sudo journalctl -u "$UNIT" -n 40 --no-pager. Для отката только исполняемого файла в этой же сессии:

~~~bash
sudo systemctl stop "$UNIT" &&
sudo cp -a "$BACKUP/limit.old" "$BIN" &&
sudo systemctl start "$UNIT"
~~~

## 3. Только если использовали Docker Compose

Перейдите в прежний каталог проекта и используйте прежние параметры Compose, включая имя проекта. Проверьте, что ps показывает работающий monitor. Если нет, сначала найдите правильный проект. Не заменяйте .env, compose.yaml, Dockerfile, не удаляйте том.

~~~bash
cd ~/limit-monitor
sudo docker compose ps
~~~

При стандартной конфигурации с build из текущего каталога:

~~~bash
(
  set -eu
  BACKUP=$(mktemp -d "$HOME/limit-backup.XXXXXXXX")
  echo "$BACKUP"
  sudo cp -a bin/limit "$BACKUP/limit.old"
  sudo install -m 755 "$STAGE/bin/limit" bin/limit
  sudo docker compose build monitor
  sudo docker compose stop monitor
  sudo docker compose cp monitor:/data "$BACKUP/data"
  sudo docker compose up -d monitor
  sudo docker compose ps
)
~~~

Если копирование после остановки завершилось ошибкой, прежний контейнер можно запустить через sudo docker compose start monitor. Для отката после замены скопируйте limit.old из выведенного каталога обратно в bin/limit и запустите sudo docker compose up -d --build monitor.

## 4. Проверить обновление

1. Откройте прежний HTTPS-адрес. Владелец панели входит по своей прежней ссылке, обновляет страницу через Ctrl+F5 и проверяет названия ПК и настройки.
2. На главной проверьте «Разница за период». При отсутствии ожидающего решения сброса прирост аккаунта должен совпадать с приростом в «Настройки → Модели» за тот же момент.
3. Если уже поступали события, проверьте значения «Сегодня» и «Среднее». Раскройте «Динамика расхода» и переключите ПК. Прогноз появится после суток полных наблюдений.
4. Раскройте «Подробная статистика», выберите «Чат» или «ПК» и проверьте сортировку по заголовкам. Сбрасывать период или менять коэффициенты не нужно.

Если пропали старые настройки, остановите новую копию и проверьте путь DB, рабочий каталог или том. Не создавайте новую ссылку владельца, пока не найдена исходная база.
