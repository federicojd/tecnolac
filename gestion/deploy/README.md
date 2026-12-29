# Desarrollo y producción

## Separación

| Entorno | Inicio | Datos | Identificación |
|---|---|---|---|
| Mac, desarrollo | `gestion/scripts/desarrollo.sh` | `gestion/data-dev/` | Banner DESARROLLO y base independiente |
| VPS, producción | `tecnolac.service` | `/srv/tecnolac/data/` | Marca PRODUCCIÓN y acceso HTTPS |

Cada carpeta tiene `.tecnolac-environment`. El programa rechaza un entorno incompatible. Producción requiere su base SQLite existente y una contraseña privada; no inicializa datos desde JSON ni incorpora precargas nuevas durante el arranque.

La carpeta histórica `gestion/data/` se conserva en la Mac. No se usa directamente como base de desarrollo ni se publica. Por pedido del usuario se instaló una copia inicial independiente en `gestion/data-dev`. El inicializador local no descarga ni copia la base de producción.

## Publicación normal

Desde la raíz del proyecto, ejecutar `./gestion/scripts/publicar.sh`, o usar el acceso de doble clic. `--preparar` ejecuta los controles y genera el paquete sin acceder al VPS.

1. Pruebas Go y `go vet`.
2. Compilación Linux amd64 sin CGO, identificada por una versión única.
3. Paquete permitido: `tecnolac-gestion`, `backup.sh` y `release.json`. El receptor rechaza archivos adicionales, enlaces, rutas anidadas, hashes incorrectos y un formato de datos incompatible.
4. Respaldo completo del VPS antes de activar.
5. Instalación en `/opt/tecnolac/releases/VERSION`; cambio atómico del enlace `current`.
6. Reinicio del servicio, con cierre ordenado de solicitudes en curso.
7. Verificación de versión y entorno en loopback y de versión por HTTPS. Un fallo revierte sólo el enlace al ejecutable anterior y reinicia, sin restaurar ni revertir registros.
8. El enlace `/opt/tecnolac/previous` conserva la versión previa. Las carpetas de releases se mantienen para diagnóstico y recuperación.

No se despliegan datos, archivos `.env`, configuración de Nginx ni unidades systemd mediante una publicación normal. Cambios de infraestructura se realizan y revisan por separado. Los cambios de esquema requieren otro procedimiento, con respaldo, compatibilidad entre versiones y plan de recuperación; no se consideran una publicación normal.

## Configuración de producción

- SSH: `deploy@192.241.151.162`.
- Sitio: https://tecnolac.neoapps.com.br.
- Servicio: `tecnolac.service`, usuario de ejecución `tecnolac`.
- Archivo privado: `/etc/tecnolac/production.env`, propietario root y modo 0600. Contiene `TECNOLAC_PASSWORD`; conservarlo fuera del repositorio.
- Drop-in: `/etc/systemd/system/tecnolac.service.d/10-environment.conf`, con `TECNOLAC_ENV=production` y `EnvironmentFile=/etc/tecnolac/production.env`.
- `TECNOLAC_PUBLIC_URL` y zona horaria de Argentina en la unidad del servicio.
- El usuario de desarrollo es `tecnolac` y su clave ficticia es `tecnolac-dev`. Producción nunca usa esta clave como alternativa automática.

## Diagnóstico y recuperación

```sh
ssh deploy@192.241.151.162
sudo systemctl status tecnolac
sudo journalctl -u tecnolac -n 100 --no-pager
readlink -f /opt/tecnolac/current
sudo systemctl status tecnolac-backup.timer
```

Si falla una publicación, revisar el mensaje y los registros. El despliegue intenta volver al programa anterior; un fallo del VPS puede requerir intervención manual. No restaurar la base por un problema del ejecutable. Un cambio de código con esquema incompatible requiere planificación y no se resuelve con un simple cambio de enlace.

Los respaldos diarios están en `/srv/tecnolac/backups/` e incluyen SQLite y el historial completo de PDFs. Las nuevas copias también incluyen la marca de entorno. Para una restauración, detener el servicio, conservar la carpeta actual, recuperar conjuntamente la base y los PDFs en una carpeta limpia sin WAL/SHM previos y conservar/crear `.tecnolac-environment` con `production`. Verificar integridad y propietario `tecnolac` antes de iniciar. Los archivos de credenciales se conservan aparte. El respaldo está en el mismo VPS: descargar copias a otro soporte.

El despliegue reinicia sesiones, por lo que los usuarios deben volver a ingresar.
