# rdctl

RustDesk en modo servidor para **macOS Intel antiguos** (sin Metal), con una utilidad para
instalarlo y gestionarlo. Todo en un solo paquete.

El cliente oficial de RustDesk usa Flutter, que necesita Metal. En equipos como un Mac mini de 2009
con macOS actualizado mediante OpenCore Legacy Patcher, la ventana no llega a crearse
(`Unable to create FlutterView; no MTLDevice`). Este proyecto empaqueta **RustDesk sin modificar,
compilado con su interfaz Sciter** (que dibuja por software), más `rdctl`, una utilidad de
línea de comandos e interfaz de texto para el servicio.

- Compatible con tus servidores `hbbs`/`hbbr` y con los demás clientes de RustDesk.
- Sin Flutter, sin Metal, compilado para CPUs sin AVX (`target-cpu=core2`).
- No hay que abrir puertos en el equipo: solo ejecutar RustDesk. (Tu servidor `hbbs/hbbr` sí
  necesita los puertos 21115-21117 accesibles.)

## Instalación

```sh
curl -fsSL https://raw.githubusercontent.com/mgoreiro/rdctl/main/packaging/macos/install.sh | sh
```

Descarga el `.pkg` de la última [release](../../releases/latest), comprueba su SHA-256 y lo instala
(pide `sudo`). Instala `/Applications/RustDesk.app` y `/usr/local/bin/rdctl`. **No arranca ni
expone nada** hasta que lo configures.

¿Prefieres hacerlo a mano? Descarga el `.pkg` y su `.sha256` de la release, compruébalo y ábrelo.
El paquete no está firmado con un certificado de Apple: si lo bajas con el navegador, ábrelo con
clic derecho → Abrir (o `xattr -d com.apple.quarantine fichero.pkg`).

## Primera configuración

Una sola vez, con tu usuario con sesión gráfica iniciada:

```sh
sudo rdctl setup --server mi.dominio.com --key CLAVE_PUBLICA
```

Instala el arranque automático, espera a que el servicio esté en marcha, aplica tu servidor y pide
la contraseña permanente (sin mostrarla). La clave pública es el contenido de `id_ed25519.pub` de tu
`hbbs`. Después, en **Ajustes del Sistema → Privacidad y seguridad**, concede a RustDesk:

- Accesibilidad
- Monitorización de entrada
- Grabación de pantalla

Y para que el equipo vuelva solo tras un reinicio, activa el **inicio de sesión automático**
(Usuarios y grupos). El servicio corre en tu sesión gráfica, no antes.

## Uso

| Comando | Qué hace |
|---|---|
| `sudo rdctl` | Interfaz de texto (estilo Turbo Vision, con temas) |
| `rdctl status` | Estado, ID y arranque automático (sale con 1 si está parado) |
| `rdctl start`, `stop`, `restart` | Controla el servicio |
| `rdctl install-agent`, `uninstall-agent` | Arranque automático (LaunchAgent del usuario) |
| `sudo rdctl configure --server … --relay … --key …` | Cambia el servidor |
| `sudo rdctl set-password` | Cambia la contraseña permanente |

`sudo` solo es necesario para cambiar servidor o contraseña: la CLI de RustDesk lo exige.

La interfaz de texto tiene temas (`F2`): `turbo`, `xterm256`, `ansi`, `ambar`, `verde`, `oscuro`,
y `auto` según los colores del terminal. Se guardan en
`~/Library/Application Support/rdctl/config.json`.

## Si venías de mgremote

El proyecto se llamaba `mgremote` (hasta la v0.2.0). Instala el paquete nuevo y listo: migra solo
el arranque automático (`com.mgremote.rustdesk` → `com.rdctl.rustdesk`), conserva tu tema y borra
el binario, el registro y los ficheros del nombre antiguo. La configuración de RustDesk (servidor,
clave, contraseña) no se toca.

## Desinstalar

```sh
rdctl uninstall-agent
sudo rm -rf /Applications/RustDesk.app /usr/local/bin/rdctl /usr/local/share/rdctl
```

## Compilar

`rdctl` es Go (`go test ./... && go build`). El paquete completo lo genera el workflow
[`release.yml`](.github/workflows/release.yml) en un runner macOS Intel: descarga
`rustdesk/rustdesk` en un commit fijo, genera la UI Sciter (`res/inline-sciter.py`), compila con
`cargo build --features inline` y monta `RustDesk.app` con `libsciter.dylib`. Ejecuta *Run workflow*
para probarlo; al subir una etiqueta `v*` publica la release.

## Licencias

- **rdctl**: [GNU AGPL v3](LICENSE), la misma licencia que RustDesk.
- **RustDesk**: GNU AGPL v3. Se distribuye **sin modificar**; el código fuente exacto es el commit
  de `rustdesk/rustdesk` indicado en cada release y en `/usr/local/share/rdctl/SOURCE.txt`.
- **Sciter** (`libsciter.dylib`): motor de interfaz de Terra Informatica, **no libre** ni AGPL. Se
  incluye sin modificar, fijado por commit y hash, junto con una copia de su
  [contrato de licencia](https://github.com/c-smile/sciter-sdk/blob/9f1724a45f5a53c4d513b02ed01cdbdab08fa0e5/license.htm).
  Ese contrato permite usarlo para crear aplicaciones comerciales o no comerciales y exige la
  atribución siguiente, que figura también en la ventana «Acerca de» de `rdctl`:

  > This Application (or Component) uses Sciter Engine (http://sciter.com/), copyright Terra
  > Informatica Software, Inc.

Este proyecto no está afiliado a RustDesk ni respaldado por sus titulares.
