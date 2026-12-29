# Tecnolac Gestión

Aplicación web en Go para administrar cuentas corrientes, productos, producción, stock, entregas y documentación de la empresa.

- **Producción:** https://tecnolac.neoapps.com.br, con SQLite y PDFs en el VPS.
- **Desarrollo:** http://127.0.0.1:8092, en la Mac con base independiente y datos ficticios.
- **Documentación de cambios:** [BITACORA.md](BITACORA.md).
- **Guía funcional y técnica:** [gestion/README.md](gestion/README.md).
- **Publicación y recuperación:** [gestion/deploy/README.md](gestion/deploy/README.md).

## Desarrollar en la Mac

Requiere Go 1.25 o superior y Python 3. Doble clic en **Iniciar Desarrollo Tecnolac.command**, o:

```sh
./gestion/scripts/desarrollo.sh
```

El comando compila la versión local y abre el navegador. En una instalación nueva crea `gestion/data-dev` con dos cuentas ficticias; en esta Mac ya se cargó, por pedido del usuario, una copia independiente de los datos iniciales locales. Los registros de prueba se conservan entre reinicios. Detener con Control+C; volver a ejecutar para compilar los cambios.

Acceso local: usuario `tecnolac`, contraseña `tecnolac-dev`. La base puede contener copias de datos iniciales para pruebas; no se sincroniza con producción. La contraseña de producción se configura en el VPS y no se publica.

## Publicar

Doble clic en **Publicar Produccion Tecnolac.command**, o:

```sh
./gestion/scripts/publicar.sh
```

Ejecuta pruebas y `go vet`, compila Linux y envía un paquete con el ejecutable, el script de respaldo y un manifiesto. El VPS respalda sus datos, activa una nueva carpeta de release y comprueba la versión localmente y por HTTPS. Si falla la activación, vuelve al programa anterior. **No envía ni restaura bases o PDFs.** Las sesiones se cierran al reiniciar la app.

Para preparar y revisar el paquete sin conectarse al VPS:

```sh
./gestion/scripts/publicar.sh --preparar
```

Requiere acceso SSH como `deploy` al VPS y su permiso `sudo` existente. No publicar cambios de esquema mediante este flujo: requieren una migración explícita.

## Datos y repositorio

Las bases, los PDFs empresariales, las planillas y las credenciales reales están excluidos de Git. No hay sincronización de datos entre la Mac y producción. Los archivos históricos anteriores se conservan localmente; el inicio de desarrollo no los modifica.

`gestion/` contiene la app activa. `app/` conserva el prototipo de notas Markdown, en pausa; no se despliega al VPS.
