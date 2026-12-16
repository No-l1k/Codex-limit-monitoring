# Limit Monitor · Инструкция для администратора ROMUL

Цель — запустить панель на VPS и передать владельцу приложения одну ссылку администратора. Устанавливать Windows-агенты, входить в аккаунт Pro или передавать кому-либо доступ по SSH не нужно.

В архиве уже есть сервер Linux x86_64 со встроенной веб-панелью. Приложение хранит статистику четырёх ПК, названия проектов и настройки в SQLite. При первом запуске база пустая. Сборка Go и Node.js на VPS не нужна. Docker при сборке скачает базовый образ Alpine.

## 1. Подготовить сервер

Команды рассчитаны на Bash в Ubuntu 26.04, пользователя с sudo и архив в домашней папке. Выполняйте блоки по порядку в одной SSH-сессии. При ошибке остановитесь и проверьте вывод.

~~~bash
uname -m
sudo ss -lntp | grep -E ':(80|443|18780)[[:space:]]' || true
command -v nginx caddy certbot docker || true
sudo docker version
sudo docker compose version
~~~

Нужна архитектура x86_64. Если нет Docker Engine или Compose, установите их по [официальной инструкции для Ubuntu](https://docs.docker.com/engine/install/ubuntu/) и повторите проверку. На сервере с работающими контейнерами сохраните текущую установку Docker.

- Порт 18780 нужен только на 127.0.0.1. Если он занят, выберите свободный порт и замените 18780 в compose.yaml, настройках прокси и командах проверки.
- Если 80 или 443 заняты, используйте имеющийся прокси по разделу 3А. Не останавливайте чужие сайты и не устанавливайте второй прокси поверх первого.
- Для свежего сервера со свободными 80 и 443 предусмотрен раздел 3Б. Нужен постоянный публичный IPv4. В сетевом экране VPS и у провайдера должны быть разрешены входящие TCP 80 и 443. Сохраните доступ по SSH. Порты 8080 и 18780 открывать наружу не нужно.

## 2. Распаковать и запустить

Для первой установки используйте отдельный пустой каталог. Если архив уже распакован в него, просто перейдите туда.

~~~bash
mkdir -p ~/limit-monitor
cd ~/limit-monitor
tar -xzf ~/romul.tar.gz
~~~

Укажите реальный публичный IPv4 сервера. Пример 192.0.2.10 замените. Если есть отдельное имя с действующим сертификатом, в ORIGIN можно указать https://имя-сайта и перейти к 3А. Адрес должен совпадать с адресом браузера, без пути и завершающего слеша.

~~~bash
IP=192.0.2.10
ORIGIN="https://$IP"
printf 'ORIGIN=%s\n' "$ORIGIN" > .env
sudo docker compose config --quiet
sudo docker compose up -d --build
sudo docker compose ps
curl -fsS http://127.0.0.1:18780/ | grep -o 'Limit Monitor'
~~~

Ожидается работающий контейнер monitor и строка Limit Monitor. Если страница не отвечает, проверьте `sudo docker compose logs --tail=80 monitor`. Дальше выберите один способ настройки HTTPS.

## 3А. Уже есть обратный прокси

Для прокси, запущенного на самом хосте, назначьте отдельный HTTPS-сайт и направьте весь трафик на http://127.0.0.1:18780. Передавайте исходный заголовок Origin и допускайте POST до 2 МиБ. Не записывайте тела запросов и cookie в журналы. Для Caddy с готовым сертификатом см. Caddyfile.example. Для Nginx можно взять location / из раздела 3Б. Если прокси сам в контейнере, его localhost относится к этому контейнеру. Подключите оба сервиса к общей приватной Docker-сети и используйте http://monitor:8080.

Для доступа по IP нужен доверенный сертификат именно на этот IP и корректный выбор сертификата при соединении без SNI. Если 443 уже обслуживает другие сайты, проще выделить отдельный поддомен с HTTPS. Не заменяйте существующий default_server. При необходимости согласуйте адрес и измените ORIGIN в .env, затем выполните `sudo docker compose up -d`. Перейдите к разделу 4.

## 3Б. Чистый сервер без домена, свободны 80 и 443

Используем Nginx и Certbot 5.4 или новее. Сертификат Let's Encrypt для IP действует около шести дней. Продление и перечитывание сертификата нужно проверить до передачи доступа. [Инструкция Let's Encrypt](https://letsencrypt.org/2026/03/11/shorter-certs-certbot).

~~~bash
echo "$IP"
sudo apt-get update
sudo apt-get install -y nginx snapd
sudo systemctl enable --now nginx
sudo snap install --classic certbot
sudo /snap/bin/certbot --version
sudo mkdir -p /var/www/limit-acme/.well-known/acme-challenge
~~~

Если Certbot уже установлен, не смешивайте способы установки. Используйте существующий Certbot версии 5.4+ и его путь вместо /snap/bin/certbot. Убедитесь, что echo показал реальный IP.

Сначала создайте HTTP-сайт для проверки владения IP. Обычные HTTP-запросы к панели здесь не обслуживаются.

~~~bash
sudo tee /etc/nginx/conf.d/limit-monitor-http.conf >/dev/null <<EOF
server {
    listen 80;
    server_name $IP;
    location ^~ /.well-known/acme-challenge/ { root /var/www/limit-acme; }
    location / { return 404; }
}
EOF
sudo nginx -t && sudo systemctl reload nginx
sudo /snap/bin/certbot certonly --webroot -w /var/www/limit-acme \
  --preferred-profile shortlived --ip-address "$IP" --cert-name limit-monitor
~~~

При запросе укажите контактный email и примите условия выпуска. Проверьте, что Certbot сообщил об успешном выпуске и указал пути /etc/letsencrypt/live/limit-monitor/. При другой директории подставьте её в следующем блоке.

~~~bash
sudo tee /etc/nginx/conf.d/limit-monitor-https.conf >/dev/null <<EOF
server {
    listen 443 ssl default_server;
    server_name $IP;
    ssl_certificate /etc/letsencrypt/live/limit-monitor/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/limit-monitor/privkey.pem;
    client_max_body_size 2m;
    location / {
        proxy_pass http://127.0.0.1:18780;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-Proto https;
    }
}
EOF
sudo nginx -t && sudo systemctl reload nginx
~~~

Настройте перечитывание после продления. Сохраните HTTP-сайт для будущих проверок.

~~~bash
sudo mkdir -p /etc/letsencrypt/renewal-hooks/deploy
sudo tee /etc/letsencrypt/renewal-hooks/deploy/limit-monitor >/dev/null <<'EOF'
#!/bin/sh
set -eu
/usr/sbin/nginx -t
/usr/bin/systemctl reload nginx
EOF
sudo chmod 755 /etc/letsencrypt/renewal-hooks/deploy/limit-monitor
sudo /snap/bin/certbot renew --cert-name limit-monitor --dry-run --run-deploy-hooks
systemctl list-timers --all | grep -i certbot
~~~

Убедитесь, что тестовое продление успешно и автоматический запуск Certbot активен. Если таймер не виден, проверьте планировщик используемой установки Certbot. [Документация по продлению](https://eff-certbot.readthedocs.io/en/stable/using.html#renewing-certificates).

## 4. Проверить и передать доступ

Из каталога ~/limit-monitor выполните проверку HTTPS без отключения проверки сертификата.

~~~bash
cd ~/limit-monitor
ORIGIN=$(sed -n 's/^ORIGIN=//p' .env)
curl -fsS "$ORIGIN/" | grep -o 'Limit Monitor'
~~~

Также откройте внешний адрес с другого устройства. Должна появиться страница «Доступ по ссылке» без предупреждений о сертификате. Только после этого один раз выполните команду ниже.

~~~bash
sudo docker compose exec monitor /limit owner
~~~

**Передайте владельцу приложения в личном сообщении полную ссылку из вывода, включая # и всё после него.** Она даёт право менять настройки, выпускать ключи и сбрасывать статистику. Не публикуйте её в общих чатах, логах или скриншотах. Обычным зрителям владелец сам создаст отдельные ссылки. Повторный запуск owner заменяет прежнюю ссылку владельца и прекращает её сеансы. При обычном перезапуске повторять команду не нужно.

Готово, когда владелец открыл «Настройки → Устройства» и видит четыре компьютера. Пока агенты не подключены, отсутствие статистики ожидаемо. Инструкция для Windows находится в README.md. Установщик уже встроен в сервер и скачивается по приглашению.

## 5. Обслуживание

Все команды выполняются в ~/limit-monitor.

~~~bash
sudo docker compose ps
sudo docker compose logs --tail=80 monitor
sudo docker compose restart monitor
~~~

Перед обновлением остановите сервис, сохраните копию базы и снова запустите его. Храните резервную копию приватно.

~~~bash
sudo docker compose stop monitor
sudo docker compose cp monitor:/data "./limit-backup-$(date +%Y%m%d-%H%M%S)"
sudo docker compose start monitor
~~~

Для обновления распакуйте новый архив в тот же каталог, сохраните свой .env и имя проекта Compose, выполните `sudo docker compose up -d --build`. Данные находятся в именованном томе monitor-data. Не удаляйте том и не используйте `docker compose down -v`.

Если панель открывается, но вход отклонён, проверьте совпадение внешнего адреса и ORIGIN, включая протокол и нестандартный порт. При ошибке 502 проверьте локальный curl из раздела 2 и адрес прокси. При проблемах с сертификатом проверьте `sudo /snap/bin/certbot certificates` и таймер продления.
