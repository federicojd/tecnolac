# Bitácora de Tecnolac

Documento de continuidad funcional y técnica. Se actualiza con cada función, corrección o cambio de operación. Las instrucciones para mantenerlo están en `AGENTS.md`.

## Estado actual

- Aplicación activa en Go: `gestion/`.
- Interfaz HTML/CSS renderizada en servidor; sin Node.js ni frontend separado.
- SQLite mediante `modernc.org/sqlite`; PDFs inmutables en una carpeta administrada.
- Producción: https://tecnolac.neoapps.com.br, detrás de Nginx, con HTTPS.
- Desarrollo: Mac, `gestion/data-dev`, base independiente con cuentas ficticias.
- Código: https://github.com/federicojd/tecnolac.
- Contraseñas reales, bases, planillas, PDFs empresariales y notas privadas fuera del repositorio.

## Funciones implementadas

| Área | Comportamiento disponible | Límites actuales |
|---|---|---|
| Acceso | Usuario/contraseña, sesión, cierre, CSRF y límite de intentos | Un solo usuario administrativo; las sesiones vencen al reiniciar |
| Clientes y proveedores | Importación histórica XLS, revisión por cuenta, búsqueda, movimientos, ajustes, anulaciones, saldos y CSV | Confirmar moneda y signos; no ejecuta pagos ni emite facturas fiscales |
| Productos | Familias, fichas, características, variantes, revisión y archivo | Validar información pendiente; no hay recetas, costos ni precios automáticos |
| Producción | Producto, fecha, lote, cantidad, edición y anulación con auditoría | No consume materias primas ni aprueba calidad automáticamente |
| Stock | Producción menos entregas por producto/lote/unidad | Se deriva de los registros; no incluye inventario inicial ni ajustes físicos independientes |
| Entregas | Cliente, producto/lote y cantidad; validación de disponibilidad y cronología | No genera cargos ni facturas automáticamente |
| Archivos | Carga de PDFs, fichas, categorías, vínculo a productos, búsqueda, descarga y archivo | Hasta 20 MB; no hay OCR ni extracción automática al cargar |
| Certificados | Avisos de vencidos y próximos 30 días; renovación con PDF e historial | Usa las fechas cargadas; no comprueba validez legal |
| Trazabilidad | Actividad, revisiones y controles contra sobreescritura o reenvío duplicado | No hay permisos por rol ni auditoría externa |
| Respaldo | JSON, ZIP de documentos y copia diaria consistente de SQLite/PDFs en VPS | No hay restauración desde la interfaz ni copia externa automática |

## Recorrido previo

La primera etapa consistió en cuestionarios por área y Markdown para relevar cómo se administra la empresa. Se desarrolló un prototipo de notas con edición visual, edición en el lugar y guardado automático en `app/`. Quedó en pausa al priorizar una herramienta operativa más palpable.

La aplicación actual se inició a partir de planillas de cuentas corrientes de clientes y proveedores. Se agregaron sucesivamente catálogo, producción, stock, entregas, biblioteca PDF, avisos de vencimiento y renovación con historial. No se inventan aquí fechas individuales de pasos anteriores que no tienen un registro independiente.

## 2026-12-28 — SQLite, certificados y primer despliegue

**Implementado:** migración desde JSON a tablas SQLite por entidad; conservación de los archivos anteriores; renovación de certificados con enlaces entre versiones; versión anterior archivada y PDF conservado; avisos basados en la versión activa. Un error de carga o de transacción conserva el certificado anterior.

**Producción:** VPS con servicio systemd, usuario dedicado, app en loopback, proxy Nginx, HTTPS con renovación automática y respaldo diario a las 03:00 de Argentina. Datos y ejecutable en carpetas distintas.

**Verificado:** pruebas funcionales de cuentas, producción, stock y entregas; migración, renovación, reenvíos, conflicto entre renovaciones y fallo SQL sin cambios parciales; `go vet` y detector de carreras; integridad SQLite y hashes PDF; login y formulario en HTTPS; restauración temporal de un respaldo.

**Referencias:** `gestion/documents.go`, `gestion/sqlite.go`, `gestion/model.go`, `gestion/deploy/`.

## 2026-12-28 — Separación de entornos y publicación

**Implementado:** inicializador de desarrollo con dos cuentas ficticias; base `gestion/data-dev`; banner visible; marcas de entorno y rechazo de carpetas incompatibles. Producción requiere una base existente y no incorpora precargas en el inicio. Cierre ordenado del servidor durante los reinicios.

**Accesos:** `Iniciar Desarrollo Tecnolac.command` y `Publicar Produccion Tecnolac.command`; el acceso anterior de Gestión también inicia desarrollo. La publicación prepara una release única, prueba, compila Linux y envía únicamente programa, script de respaldo y manifiesto. El servidor valida el paquete, respalda, activa y verifica; ante una falla intenta recuperar sólo el programa anterior.

**Credenciales:** producción en un archivo privado del VPS, conservando el acceso ya autorizado. La clave ficticia de desarrollo puede estar en el código; nunca se usa como alternativa en producción.

**Verificado:** publicación real con el nuevo comando; versión y entorno comprobados por HTTP interno y HTTPS; registros SQLite y PDFs idénticos antes/después; desarrollo con dos cuentas ficticias y acceso independiente; producción identificada y accesible con su credencial existente; pruebas Go, detector de carreras y revisión de exclusiones del repositorio. El retorno automático está implementado; no se provocó una caída deliberada en producción.

**Repositorio:** primer registro de código y documentación en `main`, sin archivos operativos ni contraseña de producción. Se usa un correo noreply de GitHub para los commits. La bitácora y las instrucciones de mantenimiento forman parte del código entregado.

**Referencias:** `gestion/environment.go`, `gestion/scripts/`, `gestion/deploy/activate-release.sh`, `gestion/deploy/README.md`.

## 2026-12-28 — Confirmación obligatoria antes de publicar

**Decisión del usuario:** todos los cambios se implementan y se prueban primero en desarrollo. La versión queda disponible en la Mac para su prueba. Sólo se publica en producción después de recibir su confirmación explícita para esos cambios.

**Aplicación:** pedir una función, superar las pruebas o subir código a GitHub no equivale a autorizar su publicación. Se puede preparar y validar el paquete con `gestion/scripts/publicar.sh --preparar`, pero no ejecutar el despliegue ni modificar producción sin confirmación.

**Documentación:** regla incorporada en `AGENTS.md` y en esta bitácora. Se revisó el diff de ambos archivos. Esta entrega sólo modifica documentación; no se realizó ningún despliegue ni se modificaron datos de desarrollo o producción.

## 2026-12-28 — Publicación confirmada y actualización del repositorio

**Autorización:** el usuario confirmó explícitamente publicar los cambios en producción y actualizar GitHub. Los cambios pendientes eran las reglas de aprobación en `AGENTS.md` y esta bitácora; no había modificaciones funcionales del programa.

**Resultado:** publicación ejecutada con `gestion/scripts/publicar.sh`. Release activa: `20261229T010835Z-2021cb2b`. Pruebas Go y `go vet` superados, compilación Linux completada y respaldo previo realizado. La versión quedó verificada en loopback y por HTTPS. No se transfirieron bases ni PDFs; los datos permanecen en `/srv/tecnolac/data`.

**Repositorio:** actualización de la documentación en `main`. Las próximas publicaciones siguen requiriendo una nueva confirmación explícita para los cambios correspondientes.

## Pendientes y decisiones para próximas funciones

- Validar con el responsable de la empresa las monedas, signos y excepciones de las cuentas importadas.
- Confirmar variantes y características de productos pendientes.
- Definir si se necesitan materias primas, recetas, costos, inventario físico y conciliación bancaria.
- Evaluar usuarios y permisos cuando participen más personas.
- Definir un destino externo para respaldos.
- Planificar expresamente cualquier cambio de esquema de producción; no copiar la base local sobre el VPS.
- Mantener esta bitácora al día con cada entrega y registrar los controles realmente ejecutados.

## Formato para próximas entradas

### AAAA-MM-DD — Nombre del cambio

- Solicitud y comportamiento final.
- Componentes o archivos principales.
- Datos afectados y compatibilidad, si corresponde.
- Verificaciones ejecutadas y resultado observado.
- Estado de publicación y limitaciones o pendientes.

No registrar contraseñas, tokens, datos de clientes ni contenido de documentos privados.
