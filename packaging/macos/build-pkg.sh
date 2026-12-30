#!/bin/bash
# Monta mgremote-<versión>-macos-intel.pkg con RustDesk.app + mgremote.
# Se ejecuta en macOS (pkgbuild). Entradas por variables de entorno:
#   APP_PATH       ruta de RustDesk.app ya compilada
#   MGREMOTE_BIN   binario de mgremote (universal o x86_64)
#   RUSTDESK_SHA   commit de rustdesk/rustdesk usado (va a SOURCE.txt)
#   SCITER_LICENSE contrato de licencia de Sciter (license.htm del SDK)
#   OUT            carpeta de salida (por defecto ./dist)
set -euo pipefail

VERSION="${1:?uso: build-pkg.sh VERSION}"
: "${APP_PATH:?falta APP_PATH}" "${MGREMOTE_BIN:?falta MGREMOTE_BIN}" "${RUSTDESK_SHA:?falta RUSTDESK_SHA}" "${SCITER_LICENSE:?falta SCITER_LICENSE}"

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
OUT="${OUT:-$ROOT/dist}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
PAYLOAD="$WORK/payload"

mkdir -p "$PAYLOAD/Applications" "$PAYLOAD/usr/local/bin" "$PAYLOAD/usr/local/share/mgremote" "$OUT"
ditto "$APP_PATH" "$PAYLOAD/Applications/RustDesk.app"
install -m 755 "$MGREMOTE_BIN" "$PAYLOAD/usr/local/bin/mgremote"
cp "$ROOT/LICENSE" "$PAYLOAD/usr/local/share/mgremote/LICENSE"
cp "$SCITER_LICENSE" "$PAYLOAD/usr/local/share/mgremote/SCITER-LICENSE.htm"
sed -e "s/@VERSION@/$VERSION/g" -e "s/@RUSTDESK_SHA@/$RUSTDESK_SHA/g" \
	"$HERE/SOURCE.txt.in" > "$PAYLOAD/usr/local/share/mgremote/SOURCE.txt"

# Los scripts deben ser ejecutables (git en Windows no conserva el bit).
cp -R "$HERE/scripts" "$WORK/scripts"
chmod 755 "$WORK"/scripts/*

# Sin esto, pkgbuild marca RustDesk.app como «reubicable»: si el equipo ya tiene otra copia
# con el mismo identificador (p. ej. en Descargas), el instalador actualizaría ESA y no
# /Applications.
pkgbuild --analyze --root "$PAYLOAD" "$WORK/components.plist" >/dev/null
python3 - "$WORK/components.plist" <<'PY'
import plistlib, sys
path = sys.argv[1]
with open(path, "rb") as f:
    comps = plistlib.load(f)
for c in comps:
    c["BundleIsRelocatable"] = False
    c["BundleHasStrictIdentifier"] = False
    c["BundleOverwriteAction"] = "upgrade"
with open(path, "wb") as f:
    plistlib.dump(comps, f)
PY

# pkgbuild exige una versión numérica.
PKG_VERSION="$VERSION"
case "$PKG_VERSION" in *[!0-9.]*|"") PKG_VERSION="0.0.0" ;; esac

PKG="$OUT/mgremote-$VERSION-macos-intel.pkg"
pkgbuild --root "$PAYLOAD" \
	--component-plist "$WORK/components.plist" \
	--identifier io.github.mgoreiro.mgremote \
	--version "$PKG_VERSION" \
	--install-location / \
	--scripts "$WORK/scripts" \
	"$PKG"

(cd "$OUT" && shasum -a 256 "$(basename "$PKG")" > "$(basename "$PKG").sha256")
echo "Paquete: $PKG"
cat "$PKG.sha256"
