#!/bin/sh
# Ставит или обновляет EasyTracker. Запускается на сервере от root из папки
# с распакованной сборкой: easytracker, web/, easytracker.service, easytracker.env.
set -eu
cd "$(dirname "$0")"

command -v systemctl >/dev/null || { echo "systemd is required" >&2; exit 1; }
id easytracker >/dev/null 2>&1 ||
	useradd --system --home-dir /var/lib/easytracker --shell /usr/sbin/nologin easytracker

install -d -m 755 /opt/easytracker
# Работающий бинарник нельзя перезаписать на месте, поэтому через rename.
install -m 755 easytracker /opt/easytracker/easytracker.new
mv -f /opt/easytracker/easytracker.new /opt/easytracker/easytracker
rm -rf /opt/easytracker/web
cp -r web /opt/easytracker/web
chmod -R a+rX /opt/easytracker/web
install -m 600 easytracker.env /etc/easytracker.env
install -m 644 easytracker.service /etc/systemd/system/easytracker.service

systemctl daemon-reload
systemctl enable easytracker
systemctl restart easytracker

# При ошибке настройки процесс сразу падает и ждёт перезапуска.
sleep 5
if ! systemctl is-active --quiet easytracker; then
	echo "easytracker did not start:" >&2
	journalctl -u easytracker -n 20 --no-pager >&2
	exit 1
fi
echo "easytracker is running"
