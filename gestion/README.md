# Tecnolac Gestión — Cuentas corrientes

Aplicación en Go con almacenamiento SQLite a partir de los dos archivos `archivos/CUENTA CORRIENTE CLIENTES.xls` y `archivos/CUENTA CORRIENTE PROVEEDORES.xls`. Los cuestionarios y la aplicación anterior se conservan separados.

## Abrir

Desarrollo: desde la carpeta principal, doble clic en `Iniciar Desarrollo Tecnolac.command` o ejecutar `./gestion/scripts/desarrollo.sh`. Abrir http://127.0.0.1:8092. Producción: https://tecnolac.neoapps.com.br. Ver `deploy/README.md` para publicar.

- Usuario fijo: **tecnolac**
- Desarrollo: contraseña **tecnolac-dev** (base local independiente para pruebas).
- Producción: contraseña privada configurada en `/etc/tecnolac/production.env`, fuera del código y del repositorio.

El acceso de desarrollo es ficticio; la credencial existente de producción se conserva en configuración privada. En modo local, el servidor escucha únicamente en esta Mac. En el VPS, Nginx publica el servicio por HTTPS en https://tecnolac.neoapps.com.br. La sesión dura hasta ocho horas y se invalida al reiniciar el servidor. La ventana de Terminal debe permanecer abierta. Para detener, Control+C.

## Primera prueba recomendada

1. Entrar a Clientes o Proveedores y abrir una cuenta conocida.
2. Comparar el último saldo guardado con el archivo original y el bloque indicado.
3. Confirmar con el responsable administrativo moneda, fórmula y signo de deuda. Las cuentas paralelas se mantienen separadas.
4. Registrar un cargo y un cobro/pago en una cuenta **nueva de prueba**, para conocer el circuito antes de cargar operaciones reales.
5. Revisar el saldo, exportar la cuenta a CSV y consultar Actividad.
6. Si un movimiento nuevo fue cargado por error, anularlo con un motivo. No se borra.

## Qué hace

- Acceso con usuario y contraseña fijos, sesiones, cierre de sesión y protección de formularios.
- Listado y búsqueda de clientes/proveedores, filtros por revisión, deuda y saldo a favor.
- Detalle paginado de cuenta: crédito, débito, saldo guardado y referencia a fila/hoja originales.
- Revisión explícita de moneda y convención del saldo antes de permitir registros nuevos o incluir la cuenta en totales.
- Cuentas nuevas con saldo cero; cargos, cobros/pagos y ajustes explicados.
- Anulación de movimientos nuevos con motivo; histórico importado inmutable.
- Cálculos de dinero en centavos enteros. Acepta `1234.56` o `1.234,56`.
- Totales separados por ARS/USD y clientes/proveedores; no mezcla monedas ni cuentas sin revisar.
- Registro de actividad, CSV de cada cuenta y descarga JSON de los datos actuales.
- Escritura atómica, respaldo anterior a cada cambio y hasta 20 respaldos locales. Protección contra dos instancias escribiendo la misma carpeta.

## Alcance y criterios de importación

El detalle de importación se conserva localmente en `docs/Analisis-importacion.md`, fuera del repositorio público. La importación representa los **valores guardados** por Excel, no un recálculo de las fórmulas. Se conserva un registro de las celdas originales, incluidas las hojas no importables. Las fechas ambiguas no se completan por deducción. No se normalizan nombres ni se juntan bloques automáticamente.

El saldo de trabajo comienza en el último saldo numérico guardado en el bloque de Excel y agrega sólo los movimientos nuevos activos. Si no hay saldo guardado, se usa el cálculo histórico, que requiere revisión. Esto permite conservar el estado de la planilla aunque existan diferencias históricas; revisar la cuenta no resuelve esas diferencias. Los importes se redondean a centavos; la vista de celdas conserva el valor original.

Una vez que existen movimientos nuevos, no se puede cambiar moneda ni convención de saldo de la cuenta. Los cobros y pagos son registros administrativos: no ejecutan transferencias. Los cargos no emiten facturas fiscales. No hay conciliación bancaria, imputación de pagos por factura ni control de cheques pendientes. Producción, stock, entregas y vencimientos de certificados se administran en sus secciones.

## Archivos y respaldos

- `data/import-inicial.json`: copia de importación con cuentas, movimientos, celdas originales e identificadores de los archivos.
- `data/tecnolac.db`: base SQLite vigente, con tablas por entidad y escrituras transaccionales.
- `data/cuentas.json`: archivo anterior conservado sin modificar; sólo se importa cuando la base SQLite todavía no fue inicializada.
- `data/respaldo-antes-sqlite.json`: copia completa previa a la migración, incluidas las celdas originales.
- `data/backups/`: últimos 20 estados anteriores. Son respaldos en el mismo disco; descargar y conservar una copia en otro soporte.
- `data/.gestion.lock`: archivo de bloqueo; el sistema operativo libera el bloqueo al cerrar el proceso. No necesita borrarse.

Para recuperar un respaldo SQLite, detener la app, conservar una copia completa de la carpeta de datos y recuperar conjuntamente la base y los PDFs. No copiar únicamente `tecnolac.db` mientras la app escribe: usar la API de backup de SQLite o detenerla y conservar también sus archivos WAL/SHM. Los JSON anteriores requieren una migración en una carpeta nueva, nunca sobrescribir una base SQLite existente. Restaurar revierte todas las acciones posteriores al respaldo.

La descarga de respaldo incluye los registros de la app; conservar además `import-inicial.json` y los XLS para disponer de las celdas originales. Los datos de prueba y los reales deben usar carpetas distintas.

## Desarrollo

Go 1.25 o superior y driver SQLite `modernc.org/sqlite` (sin CGO). Desde `gestion`:

```sh
GOCACHE=/private/tmp/tecnolac-go-cache go test ./...
GOCACHE=/private/tmp/tecnolac-go-cache go vet ./...
GOCACHE=/private/tmp/tecnolac-go-cache go build -o ../tecnolac-gestion .
```

Desde la carpeta principal:

```sh
./gestion/scripts/desarrollo.sh
```

El importador inicial requiere Python y `xlrd==2.0.2`. Para reproducirlo sin modificar los XLS:

```sh
python3 -m pip install --target /private/tmp/tecnolac-xls-deps xlrd==2.0.2
PYTHONPATH=/private/tmp/tecnolac-xls-deps python3 gestion/scripts/importar_xls.py
```

Volver a importar no mezcla movimientos nuevos ni reemplaza `cuentas.json`. Una actualización de fuentes requiere un proceso de conciliación explícito.

## Catálogo de productos

La sección **Productos** permite buscar y filtrar por familia y estado; crear fichas, editar características y generar variantes a partir de otra ficha. Se precargan cuatro familias y diez fichas de trabajo a partir del esquema manuscrito compartido el 28/12/2026. Todas comienzan **Por confirmar**. Las denominaciones QSF/MVP y algunas asociaciones necesitan validación.

Cada ficha contiene nombre, familia, variante, código interno opcional y único, formato, elaboración general, descripción, uso, aplicación, presentación comercial, unidad de venta, antimoho, natamicina, observaciones y puntos pendientes. Antimoho y natamicina son campos independientes. Los 10 kg de la nota de Plancha se registran como uso a confirmar, no como tamaño de envase comercial.

Para marcar una ficha como **Revisado**, primero resolver sus puntos pendientes. **Archivar** oculta la ficha del listado habitual sin borrarla; se puede recuperar desde el filtro Archivados y cambiar su estado. Crear variante copia la información para revisión y deja el código vacío, evitando reutilizar el del producto de origen.

Las fichas y las revisiones se guardan en SQLite, incluidas en los respaldos y en la descarga JSON. Los cambios registran los datos anteriores y posteriores en Actividad. Al abrir datos de una versión anterior, se incorpora el catálogo inicial sin modificar las cuentas ni sus movimientos; una vez guardado, no se reemplazan las correcciones con la precarga.

El esquema original se conserva como `data/productos-origen.png` y sólo se sirve a usuarios autenticados. Conservar este archivo junto con los demás datos. Esta sección es un catálogo: las cantidades de stock, fórmulas de fabricación, costos y precios se incorporarán cuando se definan sus datos y reglas.

## Producción

La sección **Producción** registra producto del catálogo, fecha de fabricación, lote, cantidad y unidad (kg, L o unidades), con observaciones opcionales. Se puede abrir el formulario desde la ficha de un producto. Los productos por confirmar se identifican como tales; los archivados no se admiten en registros nuevos.

- Un registro activo por combinación producto y lote; se conservan los ceros iniciales del lote. Si hay un error, editar el registro o anularlo con motivo. Los lotes de productos distintos pueden compartir código.
- La fecha corresponde a fabricación realizada y no puede ser futura.
- Cantidades positivas, hasta tres decimales en kg/L y enteras para unidades. Se usan milésimas enteras, sin coma flotante. Usar coma decimal, por ejemplo `125,375`; valores ambiguos como `1.234` requieren aclaración (`1,234` o `1.234,000`).
- Se conserva el nombre, código y estado de la ficha en el momento de la carga. Renombrar el producto no cambia el histórico. Si se corrige el producto seleccionado, se registra la nueva referencia y se conserva el cambio en el historial.
- Búsqueda por lote, nombre, código u observaciones; filtros por producto, fechas y estado; lista paginada y CSV del resultado filtrado. Los totales se separan por unidad y excluyen registros anulados.
- Edición con control de versión para evitar sobrescribir otra pestaña. Anulación con motivo, sin borrar el registro. Cada cambio se registra en Actividad y en los respaldos.
- Los datos se guardan en SQLite, en la tabla `production`, y se incluyen en la descarga de respaldo. Al abrir una base anterior, se conservan cuentas y catálogo, y producción comienza vacía.

La producción activa alimenta automáticamente el stock registrado. Esta etapa no consume materias primas ni confirma controles de calidad automáticamente.

## Stock por producto y lote

La sección **Stock** muestra el saldo registrado por producto, lote y unidad, con vistas por lote y por producto, filtros y exportación CSV. Cada lote permite abrir las producciones que explican su cantidad.

El saldo se calcula directamente desde las producciones activas guardadas menos las entregas activas a clientes, incluidas las anteriores a esta función. No se guarda otro saldo independiente: registrar, corregir o anular producción o entregas actualiza el stock sin una segunda carga. Si una corrección cambia producto, lote o unidad, la cantidad se refleja sólo en la nueva combinación. Los reenvíos de un mismo formulario no duplican el saldo. Se mantienen separados kg, litros y unidades.

El stock usa los nombres actuales del catálogo y conserva el acceso a los nombres históricos en las producciones de origen. Archivar o renombrar un producto no elimina sus cantidades. Se puede abrir el stock desde una ficha de producto o un registro de producción.

**Alcance:** es stock de producción menos entregas registradas. Todavía no incluye existencias anteriores que no figuren en producción, ni descuenta consumos, pérdidas u otros ajustes. La pantalla lo indica y se recalcula en cada consulta o recarga; no se actualiza en vivo una pestaña que quedó abierta mientras otra registra una operación.

No requiere migración ni un archivo de saldos adicional. Los datos se recuperan a partir del campo `production` del respaldo, junto con el catálogo. La consulta de stock no escribe ni modifica la base.

## Entregas a clientes

La sección **Entregas a clientes** registra fecha, cliente, producto/lote/unidad, cantidad y, opcionalmente, remito o referencia y observaciones. Producto, lote y unidad se seleccionan juntos desde el stock para evitar combinaciones inconsistentes. Las cuentas paralelas de un cliente se distinguen por su bloque de origen; no se fusionan automáticamente.

- Al guardar, se descuenta la cantidad del lote. Al editar, se reemplaza el efecto anterior por el nuevo; al anular con motivo, se restituye el stock. No se borran registros.
- La disponibilidad se verifica nuevamente al guardar, dentro de la misma operación bloqueada que escribe los datos. Dos entregas simultáneas no pueden consumir el mismo saldo por encima de lo disponible. Un reenvío del mismo formulario no duplica el descuento.
- Se controla también la secuencia por fecha: no se puede entregar un lote antes de su fabricación ni modificar/anular una producción de forma que deje entregas sin respaldo. Las operaciones de una misma fecha se evalúan por día, sin hora.
- Las cantidades usan la unidad del lote, con hasta tres decimales para kg/L y unidades enteras; no hay conversión implícita de unidades.
- Los nombres de cliente y producto se conservan como referencia histórica. Cada edición y anulación registra el antes y después en Actividad y en los respaldos.
- La lista tiene búsqueda, filtros por cliente, fechas y estado, paginación y exportación CSV. El stock por lote muestra producido, entregado y disponible, y permite abrir sus entregas.
- Una entrega no factura ni crea un cargo en la cuenta corriente: registra el movimiento físico. Se pueden entregar existencias de productos archivados si todavía hay stock.

Los datos se guardan en la tabla `deliveries` de SQLite y están incluidos en el respaldo JSON. Las bases anteriores comienzan sin entregas, conservando cuentas, productos y producción. El stock se deriva de ambos registros, sin un saldo paralelo que deba sincronizarse.

## Archivos PDF

La sección **Archivos** administra los PDFs de la empresa. Se incorporan copias íntegras de los tres PDFs encontrados inicialmente en `archivos/`, con categoría, asunto/producto certificado, número de registro y fechas tomadas del documento. Los datos iniciales se marcan por revisar. La vinculación inicial es a la familia del catálogo; confirmar la variante específica.

- Consultar, abrir en otra pestaña y descargar los PDFs con sesión iniciada.
- Buscar por título, archivo, registro, asunto u observaciones; filtrar por categoría, producto, estado y revisión/fechas. Las fechas de vencimiento cargadas se señalan si pasaron o están a 30 días; no certifican validez legal.
- Subir un PDF de hasta 20 MB. Se revisa extensión y estructura básica de PDF; no se extraen automáticamente sus datos ni se realiza análisis antivirus. El nombre físico se genera internamente y no depende del nombre recibido.
- Editar título, categoría, producto, asunto, número, fechas y notas. La edición de la ficha no altera el contenido del PDF; los cambios se registran en Actividad y en los respaldos.
- Archivar y recuperar, conservando siempre el PDF. No hay borrado definitivo ni reemplazo de binarios. Un PDF idéntico no se duplica aunque tenga otro nombre.
- El control de revisión evita pisar cambios hechos desde otra pestaña. Si una carga falla por un dato inválido, se conservan los textos, pero hay que seleccionar nuevamente el PDF.

Las fichas se guardan en la tabla `documents` de SQLite; los binarios están en `data/documentos/`. `data/documentos-iniciales.json` registra la precarga; no reemplaza correcciones ni archivos archivados al reiniciar. Los documentos originales de `archivos/` no se modifican.

**Respaldos:** el JSON general incluye fichas e historial, pero no los bytes de los PDFs. Usar **Respaldar PDFs** en Archivos para descargar un ZIP con `documentos.json` y la carpeta `documentos/`, incluidos los archivados. Conservar también el respaldo general o copiar la carpeta `data` completa. No hay restauración desde ZIP en la interfaz todavía. Para recuperación manual, detener la app, conservar una copia de la carpeta actual y recuperar conjuntamente las fichas y binarios correspondientes.

El inicio muestra avisos de certificados activos con vencimiento pasado, hoy o dentro de los próximos 30 días, ordenados por fecha. Incluye los datos pendientes de revisión con su indicación y excluye los archivados. Los avisos se recalculan al abrir el inicio, según la fecha local del servidor (Argentina en el VPS) y las fechas cargadas.

## Renovar certificados

Desde la ficha activa, elegir **Renovar certificado**, subir un PDF nuevo y completar sus fechas de emisión y vencimiento. El vencimiento debe avanzar respecto al anterior. La operación guarda la nueva ficha, archiva la anterior y las enlaza en una misma transacción. Si falla, la versión anterior sigue activa. El botón sólo aparece en certificados activos que todavía no fueron renovados.

El **Historial de renovaciones** muestra las versiones con acceso a sus PDFs originales. Las versiones históricas no se editan ni recuperan como activas; los avisos toman únicamente el certificado actual. Los respaldos ZIP incluyen todas las versiones.

## VPS

Sitio: **https://tecnolac.neoapps.com.br**. Conexión de administración: `ssh deploy@192.241.151.162`.

- Servicio `tecnolac.service`, usuario de ejecución dedicado `tecnolac`; reinicia ante fallas y arranca con el VPS.
- Ejecutable: `/opt/tecnolac/current/tecnolac-gestion`; datos: `/srv/tecnolac/data/`.
- App en `127.0.0.1:8092`, detrás de Nginx; HTTPS con Certbot y renovación automática del certificado del sitio.
- `TECNOLAC_PUBLIC_URL` habilita cookies Secure y confianza en las cabeceras del proxy local. Nginx reemplaza las cabeceras recibidas del cliente. El límite de intentos de acceso se aplica por IP.
- `TZ=America/Argentina/Buenos_Aires` para fechas y avisos.
- Respaldo diario a las 03:00 de Argentina, `tecnolac-backup.timer`, en `/srv/tecnolac/backups/`: copia consistente de SQLite y PDFs, con retención de 30 días. Son copias en el mismo VPS; descargar una copia a otro soporte para cubrir la pérdida del servidor.
- Diagnóstico: `sudo systemctl status tecnolac`; registros: `sudo journalctl -u tecnolac`.
- Archivos de servicio, Nginx y backup conservados en `gestion/deploy/`.

La carpeta histórica `gestion/data` no se usa en desarrollo. `gestion/data-dev` contiene las pruebas locales. La Mac y el VPS son bases independientes: **usar el sitio del VPS para los registros de trabajo desde el despliegue**. No hay sincronización bidireccional automática. Para restaurar un archivo diario, detener el servicio, conservar la carpeta anterior y recuperar `tecnolac.db`, `documentos/` y la imagen de origen en una carpeta de datos limpia con propietario `tecnolac`, sin WAL/SHM anteriores; luego iniciar y verificar integridad y documentos.

## Versión visible

El inicio de sesión y el encabezado de las páginas muestran la versión del ejecutable en uso. Desarrollo genera un identificador `dev-FECHAUTC-ID` en cada compilación mediante el iniciador; producción usa el identificador de release ya asignado por `publicar.sh`. Coincide con la cabecera `X-Tecnolac-Version`. Reiniciar desarrollo desde su iniciador para compilar cambios nuevos. El cambio visual se habilita primero en desarrollo y sólo llegará a producción tras confirmación explícita.

La base local de desarrollo se cargó con una copia de los datos iniciales conservados en `gestion/data`, incluidos catálogo, producción y PDFs. El estado de prueba anterior quedó respaldado en `.build/dev-backups/20261229T011708Z-93fe9f72`. Esta copia no se sincroniza con producción y permanece excluida de Git.

## Demostración de fórmulas (desarrollo)

En `http://127.0.0.1:8092/formula-demo`, o desde **Fórmulas · Demo**, se puede elegir un producto, calcular cantidades para un lote de entre 1 y 100000 kg enteros y recorrer tres versiones ilustrativas. Materias primas y porcentajes son ficticios; los precios y la moneda quedan por confirmar. No guarda fórmulas, no modifica existencias ni genera producción. La ruta y sus accesos están deshabilitados fuera de desarrollo. También se accede desde la ficha de un producto. No contiene la imagen ni las formulaciones privadas recibidas.

## Fórmula base en la ficha

Cada producto dispone de una referencia editable de **Fórmula base**, de hasta 12000 caracteres, guardada en el campo opcional `formula_base` de su registro SQLite y en Actividad. Se conserva al editar otros campos o usar formularios anteriores que no lo incluyan; no se copia automáticamente al crear otra variante. Es una referencia documental, sin cálculo ni consumo de materias primas.

En la ficha local de Tecnofung se cargó una transcripción parcial de la variante AAA de la imagen aportada, con porcentajes y datos pendientes. Se conserva sólo en la base privada de desarrollo, no en el código ni en los datos iniciales del repositorio. El mockup de Fórmulas sigue usando ejemplos ficticios y no toma esta referencia como receta.

## Componentes editables de la fórmula base

La ficha muestra una tabla de código, materia prima y porcentaje. **Editar componentes** permite editar, agregar usando las dos filas vacías o quitar marcando la casilla y guardando. Hasta 100 componentes, porcentajes entre 0 y 100 con hasta cuatro decimales, y suma máxima de 100 %. Los porcentajes desconocidos se dejan vacíos; se permite guardar una referencia parcial. El total se recalcula al guardar.

La vista inicial se obtiene de las líneas identificadas de la referencia; al guardar queda estructurada en `formula_components` y se marca `formula_components_set`. El texto `formula_base` se conserva aparte, sin sobrescribirlo con las ediciones de la tabla. Quitar todas las filas no vuelve a importar la referencia original. Se conservan auditoría, respaldos y controles de revisión. No consume materias primas ni registra fabricación. La funcionalidad se publicó después de la aprobación del usuario; los datos privados de referencia permanecen en la base local, sin copiarse automáticamente al VPS.
