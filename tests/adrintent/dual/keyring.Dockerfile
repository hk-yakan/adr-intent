# Dual-Ports と同じ Debian 13 のベースを使う、鍵保管庫だけの隔離試験。
FROM debian:13-slim@sha256:a29215f6a35e51e22adffa17f89e9d2ef06214e64a2bad10d765c46aea49f11f
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends dbus-daemon gnome-keyring libsecret-1-0 ca-certificates && useradd -m tester
USER tester
WORKDIR /home/tester
ENTRYPOINT ["dbus-run-session","--","/bin/bash","/probe"]
