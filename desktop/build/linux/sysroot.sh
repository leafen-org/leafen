#!/bin/sh
# Lays out the Ubuntu 24.04 files the Linux desktop app is built against and
# its AppImage carries — GTK 4, WebKitGTK 6.0 and what they load — in a folder
# of their own, for either architecture, on any Debian or Ubuntu computer: the
# packages are fetched from Ubuntu's archive by apt, which checks their
# signatures, and unpacked, none of their scripts run.
#
#   desktop/build/linux/sysroot.sh amd64|arm64 <folder>
set -eu

arch=${1:?amd64 or arm64}
root=$(mkdir -p "${2:?a folder}" && cd "$2" && pwd)
case "$arch" in
  amd64) archive=http://archive.ubuntu.com/ubuntu security=http://security.ubuntu.com/ubuntu ;;
  arm64) archive=http://ports.ubuntu.com/ubuntu-ports security=$archive ;;
  *) echo "sysroot: unknown architecture $arch" >&2; exit 1 ;;
esac
keyring=/usr/share/keyrings/ubuntu-archive-keyring.gpg
[ -e "$keyring" ] || { echo "sysroot: $keyring is missing (the package ubuntu-keyring)" >&2; exit 1; }

apt="$root/.apt"
mkdir -p "$apt/lists/partial" "$apt/archives/partial" "$apt/etc/apt.conf.d" "$apt/etc/preferences.d" "$apt/etc/trusted.gpg.d"
: > "$apt/status"
cat > "$apt/etc/sources.list" <<SOURCES
deb [arch=$arch signed-by=$keyring] $archive noble main universe
deb [arch=$arch signed-by=$keyring] $archive noble-updates main universe
deb [arch=$arch signed-by=$keyring] $security noble-security main universe
SOURCES
cat > "$apt/apt.conf" <<CONF
Dir::Etc "$apt/etc";
Dir::Etc::sourcelist "$apt/etc/sources.list";
Dir::Etc::sourceparts "/dev/null";
Dir::State::lists "$apt/lists";
Dir::State::status "$apt/status";
Dir::Cache "$apt";
Dir::Cache::archives "$apt/archives";
APT::Architecture "$arch";
APT::Architectures "$arch";
APT::Install-Recommends "false";
APT::Sandbox::User "root";
Acquire::Languages "none";
CONF
export APT_CONFIG="$apt/apt.conf"
apt-get -q update
apt-get -q -y --download-only install \
  libc6-dev libgcc-13-dev libstdc++-13-dev libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev \
  ibus-gtk4 fcitx5-frontend-gtk4 librsvg2-common glib-networking gsettings-desktop-schemas \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good gstreamer1.0-gl adwaita-icon-theme hicolor-icon-theme
# /bin, /lib and the rest are links into /usr from the start, as Ubuntu has them.
for each in bin sbin lib; do
  mkdir -p "$root/usr/$each"
  [ -e "$root/$each" ] || ln -s "usr/$each" "$root/$each"
done
[ "$arch" != amd64 ] || { mkdir -p "$root/usr/lib64"; [ -e "$root/lib64" ] || ln -s usr/lib64 "$root/lib64"; }
# Which package each file came from, for the licenses of those an AppImage
# carries (scripts/package-desktop-linux.mjs).
mkdir -p "$root/.packages"
for package in "$apt"/archives/*.deb; do
  named=$(dpkg-deb -f "$package" Package)
  dpkg-deb --show --showformat='${Package} ${Version} ${source:Package} ${source:Version}\n' "$package" > "$root/.packages/$named.named"
  dpkg-deb --fsys-tarfile "$package" | tar -t > "$root/.packages/$named.files"
  dpkg-deb --fsys-tarfile "$package" | tar -x -C "$root" --keep-directory-symlink --no-same-owner
done
rm -f "$apt"/archives/*.deb
echo "$arch" > "$root/.leafen-sysroot"
