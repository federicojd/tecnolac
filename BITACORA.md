# Bitácora de Tecnolac

Documento de continuidad funcional y técnica. Se actualiza con cada función, corrección o cambio de operación. Las instrucciones para mantenerlo están en `AGENTS.md`.

## Estado actual

- Aplicación activa en Go: `gestion/`.
- Interfaz HTML/CSS renderizada en servidor; sin Node.js ni frontend separado.
- SQLite mediante `modernc.org/sqlite`; PDFs inmutables en una carpeta administrada.
- Producción: https://tecnolac.neoapps.com.br, detrás de Nginx, con HTTPS.
- Desarrollo: Mac, `gestion/data-dev`, base independiente con una copia de los datos iniciales locales; el estado de prueba previo quedó respaldado.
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

## 2026-12-28 — Versión visible de la aplicación (sólo desarrollo)

**Implementado:** versión del ejecutable visible en el login y en el encabezado, junto al entorno. Se reutiliza el identificador `buildVersion` de la cabecera `X-Tecnolac-Version`. El iniciador local asigna una versión `dev-FECHAUTC-ID` nueva a cada compilación; el flujo de producción ya asigna el identificador de release.

**Referencias:** `gestion/main.go`, `gestion/web/layout.html`, `gestion/web/style.css`, `gestion/scripts/desarrollo.sh` y `gestion/version_test.go`.

**Verificado:** pruebas Go y `go vet` superados; coincidencia entre versión HTML y cabecera en ambos entornos mediante pruebas, incluido login y páginas autenticadas. Login y encabezado comprobados en el navegador local. Desarrollo disponible con versión `dev-20261229T011215Z-c64b6a31`.

**Publicación:** pendiente de prueba y confirmación explícita del usuario. No se modificó el VPS ni se ejecutó el despliegue. Sin cambios en datos o credenciales; las contraseñas reales no se registran aquí.

## 2026-12-28 — Versión visible publicada y datos iniciales en desarrollo

**Autorización:** el usuario aprobó la versión visible después de probarla y pidió publicarla, actualizar GitHub y cargar datos iniciales en desarrollo.

**Producción:** publicación completada con pruebas Go, `go vet`, compilación Linux y respaldo previo. Release `20261229T011650Z-21e532fa`, verificada en loopback y HTTPS; versión visible comprobada en el login web. No se transfirieron bases ni PDFs al VPS.

**Desarrollo:** copia consistente de SQLite desde la carpeta histórica local `gestion/data`, junto a los PDFs y la imagen de origen del catálogo, instalada en `gestion/data-dev` con marca `development`. Integridad SQLite y hashes de los PDFs comprobados. Base anterior completa conservada en `.build/dev-backups/20261229T011708Z-93fe9f72`. Datos iniciales y versión `dev-20261229T011723Z-609cb28d` comprobados en el navegador. No se descargaron datos del VPS para esta operación ni se sincronizan ambos entornos.

**Privacidad y documentación:** las copias y respaldos locales siguen excluidos de Git. Guías actualizadas para distinguir los datos iniciales copiados del ejemplo ficticio de una instalación nueva.

**Nuevo requisito recibido:** formularios de fabricación por producto, con versiones históricas, materias primas y costos. Se recibió una imagen ilustrativa. El usuario confirmó que la primera columna numérica expresa porcentajes; falta confirmar el significado y la moneda de las columnas de costos. No se implementó ni publicó esta función y no se incorporan la imagen ni los valores de las formulaciones al repositorio público.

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
