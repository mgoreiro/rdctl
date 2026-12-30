#!/bin/sh
# Instala la última versión de mgremote (RustDesk sin Flutter + utilidad) en macOS.
#   curl -fsSL https://raw.githubusercontent.com/mgoreiro/mgremote/main/packaging/macos/install.sh | sh
# Descarga el .pkg de la última release, comprueba su SHA-256 y lo instala (pide sudo).
set -eu

REPO="${MGREMOTE_REPO:-mgoreiro/mgremote}"

[ "$(uname -s)" = "Darwin" ] || { echo "Solo para macOS." >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "• Buscando la última versión de $REPO…"
json=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest")
pkg_url=$(printf '%s' "$json" | sed -n 's/.*"browser_download_url": *"\([^"]*\.pkg\)".*/\1/p' | head -n 1)
sum_url=$(printf '%s' "$json" | sed -n 's/.*"browser_download_url": *"\([^"]*\.pkg\.sha256\)".*/\1/p' | head -n 1)
[ -n "$pkg_url" ] && [ -n "$sum_url" ] || { echo "No se encontró el paquete en la última release." >&2; exit 1; }

name=$(basename "$pkg_url")
echo "• Descargando $name…"
curl -fL --progress-bar -o "$tmp/$name" "$pkg_url"
curl -fsSL -o "$tmp/$name.sha256" "$sum_url"

echo "• Comprobando la suma SHA-256…"
(cd "$tmp" && shasum -a 256 -c "$name.sha256")

echo "• Instalando (se pedirá la contraseña de administrador)…"
if [ "$(id -u)" -eq 0 ]; then
	installer -pkg "$tmp/$name" -target /
else
	sudo installer -pkg "$tmp/$name" -target /
fi

cat <<'EOF'

Instalado. Siguiente paso, una sola vez:

  sudo mgremote setup --server TU_SERVIDOR --key TU_CLAVE_PUBLICA

(o simplemente «sudo mgremote» para la interfaz de texto).
EOF
