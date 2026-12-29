# Despliegue de Tecnolac

- Fecha: 28/12/2026 (Argentina).
- URL principal: https://tecnolac.neoapps.com.br
- VPS: 192.241.151.162, acceso SSH con usuario `deploy`.
- Servicio: `tecnolac.service`, ejecución como usuario dedicado `tecnolac`.
- Release inicial SQLite: `/opt/tecnolac/releases/20261228-sqlite`.
- Enlace activo: `/opt/tecnolac/current`.
- Datos: `/srv/tecnolac/data/tecnolac.db` y `/srv/tecnolac/data/documentos/`.
- Puerto de la aplicación: 8092, sólo loopback. Nginx publica HTTPS.
- Certificado del sitio: Certbot webroot, renovación automática con recarga de Nginx.
- Respaldo: `tecnolac-backup.timer`, diario a las 03:00 de Argentina; carpeta `/srv/tecnolac/backups/`.

Migración verificada: 100 cuentas, 10.985 movimientos, 10 productos, 1 registro de producción, 0 entregas y 3 PDFs. Se compararon cuentas, movimientos, producción y entregas con los JSON previos; los PDFs se verificaron por SHA-256. Los archivos previos se conservan en la Mac. SQLite es la fuente de datos actual; no se reimporta el JSON al reiniciar.

Validaciones: pruebas Go (incluidas migración, renovación, repetición de formularios, renovación simultánea, fallo SQL sin cambios parciales y persistencia al reiniciar), detector de carreras y go vet. HTTPS válido y redirección HTTP, login real y formulario de renovación comprobados en el navegador. Servicio y respaldo inicial ejecutados correctamente; se verificó una restauración temporal del respaldo con la integridad de SQLite y todos los PDFs.

Desde este despliegue, usar la URL principal para registrar operaciones. El desarrollo local usa `gestion/data-dev` con registros ficticios y no se sincroniza con el VPS. La copia histórica `gestion/data` se conserva sin usar.

Para actualizar: compilar Linux amd64 sin CGO, instalar en una carpeta de release nueva, conservar el enlace anterior, apuntar `current` a la release nueva y reiniciar `tecnolac`. No volver a copiar los datos iniciales sobre los datos del VPS. Antes de cualquier cambio de esquema, ejecutar y verificar un respaldo completo. Conservar fuentes y configuración de cada release; los datos quedan separados del ejecutable.

## Separación de entornos y publicación

El flujo vigente se detalla en `gestion/deploy/README.md`. La Mac inicia con `Iniciar Desarrollo Tecnolac.command`; se publica con `Publicar Produccion Tecnolac.command`. El despliegue envía sólo el ejecutable, el script de respaldo y un manifiesto; los datos reales permanecen en `/srv/tecnolac/data`. El servicio usa `TECNOLAC_ENV=production` y carga la contraseña desde `/etc/tecnolac/production.env`, root 0600. La clave real ya no está en el código.
