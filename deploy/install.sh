#!/bin/sh
# Ставит или обновляет EasyTracker. Запускается на сервере от root из папки
# с распакованной сборкой: easytracker, web/, private/, easytracker.service, easytracker.env.
#
# Настройки сервера (вход, DATA_DIR, PORT) живут в /etc/easytracker/easytracker.env,
# деплой их только читает. Сам он пишет /etc/easytracker.env с настройками бота.
set -eu
cd "$(dirname "$0")"

app=/opt/easytracker
prev=/opt/easytracker.previous
host_env=/etc/easytracker/easytracker.env
bot_env=/etc/easytracker.env
unit=/etc/systemd/system/easytracker.service
dropin=/etc/systemd/system/easytracker.service.d/10-deploy.conf

fail() { echo "::error::$*" >&2; exit 1; }

# Значение переменной так, как его увидит сервис: побеждает последний файл.
setting() {
	{ cat "$host_env" 2>/dev/null || true; echo; cat easytracker.env; } |
		sed -n "s/^[[:space:]]*$1=//p" | tail -n 1 | tr -d '\r' |
		sed -e 's/[[:space:]]*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}

# --- Проверки. До их конца на сервере ничего не меняется. ---

command -v systemctl >/dev/null || fail "systemd is required"

case "$(setting AUTH_MODE)" in
"") fail "AUTH_MODE is not set in $host_env on the server. Set basic or google (or none, if the site is not reachable from outside)." ;;
google)
	for name in GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET GOOGLE_REDIRECT_URL GOOGLE_ALLOWED_EMAILS; do
		[ -n "$(setting $name)" ] || fail "AUTH_MODE=google needs $name in $host_env on the server."
	done ;;
basic)
	for name in BASIC_USERNAME BASIC_PASSWORD; do
		[ -n "$(setting $name)" ] || fail "AUTH_MODE=basic needs $name in $host_env on the server."
	done ;;
esac

data=$(setting LOCAL_DIR)
[ -n "$data" ] || data=$(setting DATA_DIR)
if [ -n "$data" ]; then
	case "$data" in /*) ;; *) data=$app/$data ;; esac
	[ -d "$data" ] || fail "The projects directory $data does not exist on the server."
	# Файлы остаются у прежнего владельца, сервис работает от его имени.
	user=$(stat -c %U "$data")
	case "$user" in root | UNKNOWN) fail "$data belongs to $user. Give it to a regular user: chown -R USER $data" ;; esac
else
	data=/var/lib/easytracker
	user=easytracker
fi

# --- Копия текущей установки, чтобы вернуть её при неудаче. ---

rm -rf "$prev"
install -d -m 700 "$prev"
for f in "$app/easytracker" "$app/web" "$app/private" "$bot_env" "$unit" "$dropin"; do
	if [ -e "$f" ]; then cp -a "$f" "$prev/"; fi
done

restore() {
	[ -e "$prev/easytracker" ] || return 0
	cp -a "$prev/easytracker" "$app/easytracker.new"
	mv -f "$app/easytracker.new" "$app/easytracker"
	for d in web private; do
		rm -rf "${app:?}/$d"
		if [ -e "$prev/$d" ]; then cp -a "$prev/$d" "$app/$d"; fi
	done
	for f in "$bot_env" "$unit" "$dropin"; do
		if [ -e "$prev/${f##*/}" ]; then cp -a "$prev/${f##*/}" "$f"; else rm -f "$f"; fi
	done
	systemctl daemon-reload
	# Прошлая версия без входа не должна подняться сама.
	if [ -e "$dropin" ]; then systemctl restart easytracker; else systemctl stop easytracker; fi
}
trap 'code=$?; if [ $code != 0 ]; then echo "restoring the previous version" >&2; restore; fi' EXIT

# --- Установка ---

if [ "$user" = easytracker ] && ! id easytracker >/dev/null 2>&1; then
	useradd --system --home-dir /var/lib/easytracker --shell /usr/sbin/nologin easytracker
fi

install -d -m 755 "$app" "${dropin%/*}"
# Работающий бинарник нельзя перезаписать на месте, поэтому через rename.
install -m 755 easytracker "$app/easytracker.new"
mv -f "$app/easytracker.new" "$app/easytracker"
rm -rf "$app/web"
cp -r web "$app/web"
chmod -R a+rX "$app/web"
# Конфиг хостов и SSH-ключ бота: читать их должен только сервис.
rm -rf "$app/private"
cp -r private "$app/private"
chown -R "$user" "$app/private"
chmod -R u=rwX,go= "$app/private"
install -m 600 easytracker.env "$bot_env"
install -m 644 easytracker.service "$unit"
{
	echo "# Создано deploy/install.sh, правки перезапишет следующий деплой."
	echo "[Service]"
	echo "User=$user"
	if [ "$data" = /var/lib/easytracker ]; then
		echo "StateDirectory=easytracker"
	else
		echo "ReadWritePaths=\"$data\""
	fi
} >"$dropin"
chmod 644 "$dropin"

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
echo "easytracker is running: user $user, auth $(setting AUTH_MODE), $(find "$data" -name '*.md' | wc -l) project files in $data"
