# Tecnolac: continuidad del proyecto

- Leer `BITACORA.md` y `gestion/README.md` antes de hacer cambios.
- Con cada función, corrección o cambio de configuración, actualizar `BITACORA.md` en la misma entrega: fecha, comportamiento, archivos principales, verificaciones realizadas, limitaciones y pendientes. Marcar como terminado sólo lo verificado. No inventar fechas históricas que no estén documentadas.
- La app activa está en `gestion/`; `app/` es el prototipo Markdown en pausa.
- Desarrollo se inicia con `gestion/scripts/desarrollo.sh`, usando únicamente `gestion/data-dev` y `TECNOLAC_ENV=development`.
- Todos los cambios se implementan y se prueban primero en desarrollo. Dejar la versión disponible para que el usuario la pruebe y esperar su confirmación explícita antes de publicar esos cambios en producción. Pedir una función, superar las pruebas o subir código a GitHub no autoriza un despliegue. No ejecutar `gestion/scripts/publicar.sh` en modo de publicación ni modificar producción sin esa confirmación; `--preparar` puede usarse para validar el paquete sin desplegar.
- Producción está en el VPS, con SQLite y PDFs en `/srv/tecnolac/data`. Las publicaciones normales no importan ni copian datos: usar `gestion/scripts/publicar.sh`. Los cambios de esquema requieren un procedimiento explícito con respaldo y compatibilidad; no incluirlos silenciosamente en una publicación normal.
- No versionar bases, PDFs empresariales, planillas, cuestionarios privados, contraseñas ni archivos de entorno reales. `.env.example` sólo contiene ejemplos.
- Mantener las credenciales de producción fuera del código. La clave de desarrollo es ficticia y sólo sirve para el entorno local.
- Ejecutar pruebas relevantes, `go vet` y compilación Linux antes de publicar; conservar la verificación de salud y el retorno automático al programa anterior. Nunca restaurar datos automáticamente por una falla de despliegue.
