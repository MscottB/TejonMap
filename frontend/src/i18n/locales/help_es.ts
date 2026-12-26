export const helpEs = {
  'helpCenter.eyebrow': 'DOCUMENTACIÓN OFFLINE · CENTRO DE AYUDA',
  'helpCenter.title': 'Centro de Ayuda de TejonMap',
  'helpCenter.subtitle':
    'Guía completa para instalar, auditar, mapear, documentar y compartir arquitectura de bases de datos en modo solo lectura.',
  'helpCenter.searchPlaceholder':
    'Buscar módulos, procesos, términos (ej. tejonmap_ro, AMBER, Graph-RAG, DPAPI, bundle)…',
  'helpCenter.searchClear': 'Limpiar búsqueda',
  'helpCenter.searchResults': '{count} coincidencias encontradas',
  'helpCenter.searchEmpty': 'No encontramos secciones que coincidan con «{query}».',
  'helpCenter.tocTitle': 'Índice rápido',
  'helpCenter.tocStart': 'Primeros pasos',
  'helpCenter.tocCapabilities': 'Qué puede hacer y qué considerar',
  'helpCenter.tocModules': 'Módulos (12 guías)',
  'helpCenter.tocProcesses': 'Procesos paso a paso',
  'helpCenter.tocGlossary': 'Glosario A–Z',
  'helpCenter.tocShortcuts': 'Atajos de teclado',
  'helpCenter.tocTroubleshooting': 'Solución de problemas',
  'helpCenter.openModuleBtn': 'Ir al módulo',
  'helpCenter.zoomHint': 'Clic para ampliar captura',
  'helpCenter.lightboxClose': 'Cerrar vista ampliada',
  'helpCenter.lightboxAria': 'Vista ampliada de captura de pantalla',
  'helpCenter.glossaryAll': 'Todas',
  'helpCenter.glossaryFilterLabel': 'Filtrar glosario por letra',

  // Task index
  'helpCenter.tasks.title': '¿Qué quieres hacer?',
  'helpCenter.tasks.lead': 'Elige una tarea y salta directo a los pasos.',
  'helpCenter.tasks.groupStart': 'Empezar y documentar',
  'helpCenter.tasks.groupFind': 'Averiguar y revisar',
  'helpCenter.tasks.t1': 'Conectar y escanear mi primer servidor',
  'helpCenter.tasks.t2': 'Saber qué puede hacer la app y qué necesita',
  'helpCenter.tasks.t3': 'Documentar una tabla o un procedimiento',
  'helpCenter.tasks.t4': 'Hacer una consulta sin riesgo de cambiar datos',
  'helpCenter.tasks.t5': 'Preparar contexto para mi asistente de IA',
  'helpCenter.tasks.t6': 'Compartir mi catálogo con un colega',
  'helpCenter.tasks.t7': 'Ver qué forma una tabla y qué alimenta',
  'helpCenter.tasks.t8': 'Ver qué jobs fallan y cada cuánto corren los procedimientos',
  'helpCenter.tasks.t9': 'Ver quién tiene acceso a una tabla, vista o procedimiento',
  'helpCenter.tasks.t10': 'Ver toda una base de datos en el mapa',
  'helpCenter.tasks.t11': 'Encontrar una cuenta entre miles',
  'helpCenter.tasks.t14': 'Congelar una línea base y comparar cambios (o cruzar DESA vs. PROD)',
  'helpCenter.tasks.t15': 'Trazar una cascada SQL multi-salto y efecto dominó (triggers, SPs y tablas)',
  'helpCenter.tasks.t16': 'Descartar BDs sin uso e identificar una BD desde el código fuente',
  'helpCenter.tasks.t17': 'Categorizar qué BDs, tablas, SPs y cuentas usa cada aplicación o servicio',
  'helpCenter.tasks.t18': 'Generar y guardar un reporte ejecutivo o técnico (HTML, CSV y Markdown)',
  'helpCenter.tasks.t12': 'Entender un término técnico',
  'helpCenter.tasks.t13': 'Resolver un problema frecuente',

  // Getting started
  'helpCenter.start.title': 'Primeros pasos',
  'helpCenter.start.lead':
    'TejonMap se ejecuta 100% en tu equipo Windows 10/11 (x64) sin nube obligatoria. Todo el catálogo se guarda cifrado localmente y la app nunca ejecuta sentencias de escritura contra tus servidores.',
  'helpCenter.start.card1Title': '1. Instalación y datos locales',
  'helpCenter.start.card1Body':
    'El instalador oficial instala el binario por usuario en %LOCALAPPDATA%\\Programs\\TejonMap sin requerir permisos de administrador. Tu catálogo cifrado (SQLite) y bitácora viven en %APPDATA%\\TejonMap y se conservan intactos al actualizar.',
  'helpCenter.start.card2Title': '2. Aviso AS-IS y bóveda cifrada',
  'helpCenter.start.card2Body':
    'Al iniciar por primera vez aceptas el aviso AS-IS y puedes configurar una Frase Maestra opcional (Argon2id + AES-256-GCM). Sin Frase Maestra las credenciales se protegen con Windows DPAPI; al activarla, las contraseñas de servidores y claves de IA pasan cifradas dentro de la bóveda local y se eliminan del Administrador de Credenciales de Windows.',
  'helpCenter.start.card3Title': '3. Cuenta dedicada tejonmap_ro',
  'helpCenter.start.card3Body':
    'Recomendamos crear un login dedicado de solo lectura (por ejemplo tejonmap_ro) con VIEW ANY DEFINITION en SQL Server, pg_read_all_stats en PostgreSQL o SELECT, SHOW VIEW y PROCESS en MySQL/MariaDB. Desde Servidores puedes generar el script SQL listo para ejecutar.',
  'helpCenter.start.card4Title': '4. Actualizaciones verificadas',
  'helpCenter.start.card4Body':
    'TejonMap verifica nuevas versiones en GitHub Releases y valida la firma digital Ed25519 (contra la clave pública oficial incrustada) junto con el hash SHA-256 antes de ejecutar el instalador, limpiando los temporales automáticamente.',

  // Capabilities and considerations
  'helpCenter.caps.title': 'Qué puede hacer y qué considerar',
  'helpCenter.caps.lead': 'Una fila por capacidad: qué hace, si funciona en SQL Server, PostgreSQL y MySQL / MariaDB, y qué necesita o qué límites tiene.',
  'helpCenter.caps.colCap': 'Capacidad y qué hace',
  'helpCenter.caps.colSql': 'SQL Server',
  'helpCenter.caps.colPg': 'PostgreSQL',
  'helpCenter.caps.colMysql': 'MySQL / MariaDB',
  'helpCenter.caps.colLimits': 'Qué necesita / límites',
  'helpCenter.caps.yes': 'Sí',
  'helpCenter.caps.na': 'No depende del motor',
  'helpCenter.caps.scan.name': 'Escaneo y auditoría de seguridad',
  'helpCenter.caps.scan.what': 'Lee la estructura de tus servidores y la guarda en tu equipo. Nunca escribe en ellos.',
  'helpCenter.caps.scan.limits': 'Se recomienda una cuenta dedicada de solo lectura. Antes de escanear, la app audita la cuenta y la marca en verde, ámbar o rojo. Todo es de solo lectura en los servidores escaneados. El catálogo se guarda cifrado en tu equipo.',
  'helpCenter.caps.map.name': 'Mapa de Arquitectura y Cascada SQL',
  'helpCenter.caps.map.what': 'Dibuja cómo se conectan servidores, bases de datos y tablas en 3 niveles, más el modo Cascada SQL para visualizar cadenas multi-salto de triggers, SPs y tablas.',
  'helpCenter.caps.map.limits': 'El Nivel 3 (ER Enfocado) tiene las pestañas «Diagrama», «Relaciones FK» e «Impacto». El modo «Cascada SQL» dibuja saltos de triggers, llamadas entre SPs y escrituras/lecturas con inspector lateral y envío al Constructor IA. Límite: en bases muy grandes el diagrama ER dibuja solo las tablas más conectadas y lo avisa; la tabla de relaciones FK las lista todas.',
  'helpCenter.caps.explorer.name': 'Explorador, permisos e Identificador de BD',
  'helpCenter.caps.explorer.what': 'Busca objetos, columnas (mostrando servidor, BD y tipo de dato) y rutinas; incluye «Lente Dual de Permisos» e «Identificar BD desde código».',
  'helpCenter.caps.explorer.limits': 'Opera 100 % sin conexión sobre el catálogo local cifrado. «Identificar BD desde código» pega múltiples tablas/columnas/SPs y rankea las bases candidatas con cobertura, tipos exactos y fechas de último uso.',
  'helpCenter.caps.lineage.name': 'Linaje y Cascada SQL multi-salto',
  'helpCenter.caps.lineage.what': 'Muestra qué procedimientos, funciones y triggers escriben o leen una tabla y traza el efecto dominó completo en cadena (hasta 6 saltos).',
  'helpCenter.caps.lineage.sql': 'Sí. Sigue triggers, llamadas entre SPs y referencias a otras bases del mismo servidor.',
  'helpCenter.caps.lineage.pg': 'Sí, dentro de la misma base de datos (triggers, funciones PL/pgSQL con bloques $function$, procedimientos y distinción exacta entre mayúsculas y minúsculas en nombres entre comillas).',
  'helpCenter.caps.lineage.mysql': 'Sí. Sigue triggers, rutinas, referencias entre bases del mismo servidor (otra_bd.tabla) y eventos programados.',
  'helpCenter.caps.lineage.limits': 'Se deduce estáticamente del código de las rutinas escaneadas (incluidos CTEs actualizables, MERGE, SELECT/OUTPUT INTO, SET NOCOUNT ON, nombres con tildes o ñ, comillas escapadas y UPDATE ... JOIN en MySQL). Marca ciclos y avisa cuando hay SQL dinámico (EXEC/EXECUTE) o rutinas cifradas; no sigue cargas externas (apps/ETL).',
  'helpCenter.caps.activity.name': 'Actividad del servidor, último uso e inactividad',
  'helpCenter.caps.activity.what': 'Muestra frecuencia de rutinas, jobs programados y último uso/inactividad resistente a reinicios (DML/DDL) por BD y tabla.',
  'helpCenter.caps.activity.sql': 'Sí. Frecuencia y fechas DML (sys.dm_db_index_usage_stats) requieren VIEW SERVER STATE; fechas DDL provienen de sys.objects; jobs de SQL Agent requieren SELECT en msdb. Conserva las fechas más recientes tras reinicios.',
  'helpCenter.caps.activity.pg': 'Sí. Conteos DML desde pg_stat_database / pg_stat_user_tables (fecha de último escaneo en PostgreSQL 16+ y variación de contadores entre escaneos en versiones anteriores); no guarda fechas DDL en catálogo. Frecuencia usa track_functions y jobs usan pg_cron.',
  'helpCenter.caps.activity.mysql': 'Sí. Fechas CREATE_TIME/UPDATE_TIME/LAST_ALTERED desde information_schema y conteos de lecturas/escrituras desde performance_schema (si está activo), detectando actividad por variación entre escaneos. Eventos desde information_schema.EVENTS.',
  'helpCenter.caps.activity.limits': '100 % solo lectura (0 filas de negocio leídas). Clasifica en Activa, Sin uso · N días, Con actividad, Ventana corta o Sin datos, avisando reinicios o referencias entrantes antes de dar de baja.',
  'helpCenter.caps.sizing.name': 'Peso estimado (bases, tablas y columnas)',
  'helpCenter.caps.sizing.what': 'Estima almacenamiento en KB, MB, GB o TB para planificar migraciones y ports usando solo metadatos (0 filas leídas).',
  'helpCenter.caps.sizing.sql': 'Sí. Espacio ocupado real y sin usar (sys.master_files y sys.allocation_units), evitando doble conteo de índices e incluyendo vistas indexadas.',
  'helpCenter.caps.sizing.pg': 'Sí. pg_database_size, pg_total_relation_size (TOAST separado de mapas de página), particiones multinivel y pg_stats.avg_width ponderado por filas no nulas.',
  'helpCenter.caps.sizing.mysql': 'Sí. information_schema.TABLES incluyendo tablas versionadas del sistema y resguardo ante innodb_file_per_table desactivado.',
  'helpCenter.caps.sizing.limits': 'Conserva hasta 4 decimales (~0,1 KB), actualiza en escaneos normales sin falsos diffs, preserva tamaños previos en bajo impacto y excluye BDs no visibles en totales. Exporta CSV con BOM UTF-8 respetando anonimización.',
  'helpCenter.caps.access.name': 'Accesos & Cuentas',
  'helpCenter.caps.access.what': 'Lista cuentas, roles, nivel de acceso y custodia (quién es responsable de cada cuenta). El modo «Por objeto» muestra quién puede acceder a una tabla, vista o procedimiento.',
  'helpCenter.caps.access.pg': 'Sí. Incluye dueños (acldefault), USAGE de esquemas (los permisos sobre objetos/rutinas sin USAGE no cuentan), CREATE en esquema como escritura y aviso de roles privilegiados asumibles vía SET ROLE (NOINHERIT o set=true).',
  'helpCenter.caps.access.mysql': 'Sí. Lista cuentas usuario@host, roles (incluidos mandatory_roles en MySQL 8), revocaciones parciales (partial_revokes) y modo «Por objeto». Para ver cuentas de terceros necesita SELECT sobre mysql.* (sin ese permiso solo muestra la cuenta conectada).',
  'helpCenter.caps.access.limits': 'Filtros para listas grandes: búsqueda, tipo, rol, solo con sesiones activas, orden y «Limpiar filtros». Al filtrar o exportar por una base se muestra el nivel real de esa base. «Por objeto» separa permisos directos, vía rol, esquema/BD, guest (SQL Server cuando CONNECT está activo), dueños y DENY (excluyendo grants anulados por DENY o DENY CONNECT SQL).',
  'helpCenter.caps.logbook.name': 'Bitácora',
  'helpCenter.caps.logbook.what': 'Guarda descripciones, marcadores, etiqueta de aplicación y dependencias de cada objeto.',
  'helpCenter.caps.logbook.sql': 'Sí. Las vistas indexadas se muestran como vistas normales.',
  'helpCenter.caps.logbook.pg': 'Sí. Las vistas materializadas llevan la marca «MAT».',
  'helpCenter.caps.logbook.limits': 'El árbol del catálogo lista «Tablas» y «Vistas» por separado. Cada objeto y cada rutina tiene una sección «Quién tiene acceso».',
  'helpCenter.caps.history.name': 'Historial & Cambios (Líneas base y Diff)',
  'helpCenter.caps.history.what': 'Congela fotografías inmutables de metadatos (0 filas), compara cambios críticos y cruza ambientes como DESA vs. PROD.',
  'helpCenter.caps.history.limits': '100 % local y cifrado (gzip + AES-256-GCM). Sobrevive a re-escaneos o eliminaciones del catálogo. Las vistas se comparan por hash de su definición SQL (no línea a línea) y las líneas base anteriores sin hash muestran un aviso. Exporta a Markdown, HTML autocontenido, JSON o al Constructor IA y puede viajar opcionalmente en paquetes .tejonmap (deduplicado por SHA-256).',
  'helpCenter.caps.applications.name': 'Aplicaciones & Servicios',
  'helpCenter.caps.applications.what': 'Mapea qué BDs, tablas, vistas, rutinas, cuentas y servicios externos utiliza cada aplicación o plataforma, descubre activos offline desde notas/custodia/sesiones y detecta activos compartidos y BDs sin dueño.',
  'helpCenter.caps.applications.limits': '100 % offline y cifrado en reposo. Las referencias usan claves canónicas que sobreviven a re-escaneos y se remapean automáticamente al importar paquetes .tejonmap.',
  'helpCenter.caps.reports.name': 'Reportes ejecutivos y técnicos',
  'helpCenter.caps.reports.what': 'Genera informes 100 % offline en HTML (con logo opcional), CSV por tabla y Markdown usando plantillas rápidas o configuraciones guardadas.',
  'helpCenter.caps.reports.limits': 'Alcance combinado (servidores, bases exactas, aplicación o grupo de favoritos), columnas separadas de conexión y uso, criterios ajustables de limpieza, riesgos de acceso y tareas programadas con fallos. Oculta patrones de secretos conocidos y anonimiza hosts, IPs y cuentas bajo demanda o por política TI.',
  'helpCenter.caps.queries.name': 'Consultas SQL',
  'helpCenter.caps.queries.what': 'Ejecuta consultas estrictamente de solo lectura.',
  'helpCenter.caps.queries.sql': 'Sí. Admite variables locales (DECLARE @x / SET @x) antes del SELECT.',
  'helpCenter.caps.queries.pg': 'Sí. Sin variables DECLARE / SET.',
  'helpCenter.caps.queries.mysql': 'Sí. Sin variables DECLARE / SET.',
  'helpCenter.caps.queries.limits': 'Límite de filas de hasta 10.000. Si una consulta se rechaza, el mensaje dice si la bloqueó el Escudo de Solo Lectura o si el servidor devolvió un error.',
  'helpCenter.caps.context.name': 'Constructor de Contexto IA',
  'helpCenter.caps.context.what': 'Empaqueta esquemas, FKs, relaciones inferidas/virtuales, rutinas (completo o resumen), reglas de negocio y notas en M-Schema compacto, Markdown, JSON o Mermaid.',
  'helpCenter.caps.context.limits': 'Con 0 filas de datos y 0 contraseñas; hosts anonimizados y secretos redactados incluso en objetivo/reglas. Incluye recetas 1-clic, barra de salud, pesos ~tok y copia dividida 1/N.',
  'helpCenter.caps.bundles.name': 'Paquetes de Equipo (.tejonmap) y espacios',
  'helpCenter.caps.bundles.what': 'Comparte catálogos, mapas, notas y consultas en archivos cifrados .tejonmap y separa equipos o clientes por espacios.',
  'helpCenter.caps.bundles.limits': 'Sin contraseñas ni claves API. Al importar eliges un espacio separado o fusionar con el actual.',
  'helpCenter.caps.updates.name': 'Actualizaciones y gobernanza TI',
  'helpCenter.caps.updates.what': 'Busca versiones nuevas (mostrando siempre las novedades publicadas en GitHub, incluso con límite temporal de la API) y verifica firma digital Ed25519 y SHA-256 antes de instalar. Admite políticas corporativas de TI.',
  'helpCenter.caps.updates.limits': 'Una política TI puede exigir TLS estricto, bloquear overrides ÁMBAR o pausar la IA y las actualizaciones.',

  // Modules section header
  'helpCenter.modules.title': 'Guía visual por módulo',
  'helpCenter.modules.lead':
    'Cada vista de TejonMap cumple un rol concreto dentro del ciclo de descubrimiento, documentación y colaboración. Haz clic en cualquier captura para inspeccionarla a pantalla completa.',

  // 8 Module Guides
  'helpCenter.mod.servers.title': '1. Servidores & Seguridad',
  'helpCenter.mod.servers.badge': 'Firewall RO · Semáforo',
  'helpCenter.mod.servers.summary':
    'Registra instancias SQL Server (2008 R2–2022), PostgreSQL (9.5–17), MySQL (5.7–8.4) y MariaDB (10.6–11), ejecuta la auditoría de solo lectura antes de escanear y consulta el registro inmutable de auditoría.',
  'helpCenter.mod.servers.b1':
    'Semáforo de cumplimiento: VERDE (cuenta RO estricta, lista para escanear), ÁMBAR (permisos elevados: exige override temporal/sesión con motivo y ticket opcional) o ROJO (sysadmin/superuser: bloqueado por seguridad).',
  'helpCenter.mod.servers.b2':
    'Generador de script tejonmap_ro: copia el DDL mínimo necesario para SQL Server o PostgreSQL directo desde cada tarjeta.',
  'helpCenter.mod.servers.b3':
    'Escaneo seguro con progreso en vivo, cancelación inmediata, registro de auditoría encadenado con SHA-256, botón visible «Elegir BDs», re-escaneo en un clic de las bases con errores o avisos del último escaneo y lectura de permisos sin bloqueos en SQL Server.',
  'helpCenter.mod.servers.b4': 'Paginación, filtros y orden en Servidores, Explorador, Accesos & Cuentas y Constructor de Contexto IA para que cientos de servidores, bases y tablas sigan siendo manejables.',
  'helpCenter.mod.servers.b5': 'Cuándo conviene un escaneo completo o selectivo: por defecto «Omitir bases sin cambios de esquema (incremental)» acelera re-escaneos; desmárcalo en «Elegir BDs» al otorgar permisos nuevos (p. ej. VIEW SERVER STATE o msdb) o usa «Re-escanear fallidas» / «Solo fallidas» para reintentar únicamente las bases pendientes sin afectar el resto del catálogo.',
  'helpCenter.mod.servers.caption':
    'Vista Servidores & Seguridad mostrando instancias auditadas en VERDE, filtros por semáforo y acceso al script tejonmap_ro.',

  'helpCenter.mod.map.title': '2. Mapa de Arquitectura',
  'helpCenter.mod.map.badge': 'Topología · 3 niveles · Cascada SQL',
  'helpCenter.mod.map.summary':
    'Visualiza cómo se conectan servidores, bases de datos y tablas mediante Linked Servers, FDW, claves foráneas, enlaces manuales y el modo interactivo Cascada SQL para seguir efectos dominó multi-salto.',
  'helpCenter.mod.map.b1':
    'Navegación multinivel: Nivel 1 (Servidores y enlaces externos), Nivel 2 (Bases de datos) y Nivel 3 (Tablas, vistas y FK).',
  'helpCenter.mod.map.b2':
    'Distingue visualmente conexiones detectadas del motor (línea continua) frente a enlaces documentados manualmente (línea punteada).',
  'helpCenter.mod.map.b3':
    'Exporta diagramas o agrega nodos clave directamente al Constructor de Contexto IA.',
  'helpCenter.mod.map.b4': 'En el Nivel 3 (ER Enfocado) puedes ver una base entera con «Ver toda la base» o solo las tablas que marques, y cambiar entre las pestañas «Diagrama», «Relaciones FK» e «Impacto». Una línea de estado dice si ves toda la base o una parte.',
  'helpCenter.mod.map.b5': 'Vista rápida (pop-up): haz clic secundario sobre cualquier tabla, vista o rutina en el Mapa o Cascada SQL para inspeccionar columnas, relaciones, accesos y código SQL sin perder el zoom ni tu posición.',
  'helpCenter.mod.map.b6': 'Exportar PNG y SVG: guarda el diagrama completo (Niveles 1–3 y Cascada SQL) sin recortes desde la barra del lienzo; para diagramas muy grandes se recomienda SVG para conservar nitidez total.',
  'helpCenter.mod.map.b7': 'Listas de bases enriquecidas y filtros limpios: tanto «Abrir base de datos» como el Inspector de Grafo muestran estado operativo, punto de color de marcador, aplicaciones vinculadas e indicador de descripción (marcadas primero). Las opciones de nodos externos, puentes de sesión y ocultar sueltos inician desactivadas con insignia de disponibilidad cuando hay datos para mostrar.',
  'helpCenter.mod.map.caption':
    'Mapa topológico interactivo con nodos SQL Server, PostgreSQL y relaciones entre motores.',

  'helpCenter.mod.explorer.title': '3. Explorador & Permisos',
  'helpCenter.mod.explorer.badge': 'Esquema · Matriz de accesos',
  'helpCenter.mod.explorer.summary':
    'Inspecciona tablas, columnas, tipos de datos, llaves primarias/foráneas, procedimientos almacenados y la matriz de permisos efectivos por usuario o por objeto.',
  'helpCenter.mod.explorer.b1':
    'Búsqueda instantánea offline en modo «Contiene» o «Palabra exacta» sobre nombres de objetos, columnas, definiciones SQL y notas, además de lista rápida de bases de datos con estado operativo, aplicación vinculada e indicador de descripción.',
  'helpCenter.mod.explorer.b2':
    'Análisis de impacto y rastreo de columnas: descubre qué procedimientos o funciones leen/escriben una tabla o usa «Rastrear» en cualquier columna (p. ej. un ID numérico) para encontrar su posible tabla catálogo (FK, PK coincidente, nombre similar o JOIN en SPs), otras tablas con esa columna y las rutinas que la usan.',
  'helpCenter.mod.explorer.b3':
    'Auditoría de privilegios: consulta «¿A qué accede este login?» o «¿Quién tiene acceso a esta tabla?» incluyendo herencia de roles.',
  'helpCenter.mod.explorer.b4': 'Linaje y Cascada multi-salto: traza qué triggers, procedimientos y funciones leen o escriben una tabla en cadena (efecto dominó) y ábrelo en el Mapa o envíalo al Constructor IA.',
  'helpCenter.mod.explorer.b5': 'Actividad, inactividad, peso y coincidencia de BD: revisa último uso resistente a reinicios (ordenable por «Más tiempo sin uso»), estima el peso de BDs, tablas y columnas pesadas (4 decimales, sin doble conteo, TOAST/particiones y CSV con BOM UTF-8; 0 filas leídas) o pega identificadores de tu código para hallar la BD exacta.',
  'helpCenter.mod.explorer.b6': 'Grupos de favoritos: organiza tus marcadores en grupos con nombre, filtra por grupo, cambia elementos de carpeta o renombra grupos completos desde el panel de favoritos.',
  'helpCenter.mod.explorer.b7': 'Permisos agrupados: en la Lente de Permisos alterna entre vista agrupada por categoría (Bloqueos DENY siempre visibles, Administración, Escritura, Ejecución, Lectura y Básico) y tabla detallada.',
  'helpCenter.mod.explorer.caption':
    'Explorador de catálogo con inspección de columnas, relaciones y pestaña de permisos efectivos.',

  'helpCenter.mod.logbook.title': '4. Bitácora de Conocimiento',
  'helpCenter.mod.logbook.badge': 'Notas · Marcadores · RAG',
  'helpCenter.mod.logbook.summary':
    'Centraliza el conocimiento funcional del equipo: documenta propósito de negocio, clasifica objetos críticos, declara dependencias lógicas y haz preguntas asistidas por IA.',
  'helpCenter.mod.logbook.b1':
    'Cobertura de documentación por base de datos con separación clara entre notas humanas verificadas y borradores generados por IA.',
  'helpCenter.mod.logbook.b2':
    'Marcadores de importancia (Crítico, Importante, Revisar, Obsoleto), favoritos, grupos y etiquetas.',
  'helpCenter.mod.logbook.b3':
    'Dependencias manuales entre sistemas o bases (ej. «Pedidos alimenta a Facturas») integradas automáticamente en el Contexto IA.',
  'helpCenter.mod.logbook.b4': 'Catálogo ordenado con favoritos y marcados primero (o alfabético) y etiqueta de aplicación de texto libre entre paréntesis junto al nombre de un servidor, base o tabla, p. ej. ContabilidadDB (Facturación ERP).',
  'helpCenter.mod.logbook.b5': 'Descripciones más rápidas: Ctrl+Enter guarda y un modo permite describir todas las columnas de una tabla de una pasada.',
  'helpCenter.mod.logbook.b6': 'El árbol del catálogo lista «Tablas» y «Vistas» por separado (en PostgreSQL las vistas materializadas llevan la marca «MAT») y cada objeto o rutina tiene una sección «Quién tiene acceso».',
  'helpCenter.mod.logbook.b7': 'Aplicaciones vinculadas desde la Bitácora: asocia o crea aplicaciones directamente en la ficha del elemento con sincronización única hacia Aplicaciones & Servicios.',
  'helpCenter.mod.logbook.b8': 'Conversión de etiquetas: convierte una etiqueta corta antigua en una aplicación formal con un clic o usa el aviso «Unificar ahora» para migrar etiquetas previas sin perder roles ni notas.',
  'helpCenter.mod.logbook.b9': 'Peso e inactividad en la base: el árbol y el inspector muestran almacenamiento estimado (ranking de tablas más pesadas con barras proporcionales), último uso resistente a reinicios y orden «Tamaño ↓» o «Más tiempo sin uso».',
  'helpCenter.mod.logbook.caption':
    'Bitácora de Catálogo con resumen por base de datos, editor de notas y etiquetas de importancia.',

  'helpCenter.mod.queries.title': '5. Consultas SQL',
  'helpCenter.mod.queries.badge': 'AST Guard · Exportación',
  'helpCenter.mod.queries.summary':
    'Biblioteca de consultas SQL reutilizables con ejecutor protegido en 4 capas: solo permite SELECT/WITH (y, en SQL Server, variables locales con DECLARE/SET antes del SELECT) dentro de transacciones READ ONLY con límite de filas y timeout.',
  'helpCenter.mod.queries.b1':
    'Bloqueo preventivo (AST Guard): rechaza automáticamente INSERT, UPDATE, DELETE, DROP, ALTER, EXEC o bloques múltiples antes de enviar nada al servidor.',
  'helpCenter.mod.queries.b2':
    'Organiza consultas por grupo, etiquetas, favoritos y cuenta recomendada, o impórtalas/expórtalas en JSON.',
  'helpCenter.mod.queries.b3':
    'Exporta resultados con streaming a CSV, TSV, JSON o Markdown seleccionando las columnas necesarias.',
  'helpCenter.mod.queries.b4': 'Si una consulta se rechaza, el mensaje indica si la bloqueó el Escudo de Solo Lectura de TejonMap (y por qué) o si el servidor devolvió un error (permisos de la credencial, sintaxis o tiempo de espera).',
  'helpCenter.mod.queries.b5': 'Límite de filas seleccionable hasta 10.000 y selector de bases que muestra la etiqueta de aplicación, el estado y los marcadores de cada base, con las marcadas primero.',
  'helpCenter.mod.queries.caption':
    'Consultas SQL (solo lectura) con biblioteca guardada, editor SQL protegido y vista de resultados.',

  'helpCenter.mod.context.title': '6. Constructor de Contexto IA',
  'helpCenter.mod.context.badge': 'Graph-RAG · M-Schema · Privacidad',
  'helpCenter.mod.context.summary':
    'Empaqueta el esquema exacto, relaciones FK, relaciones inferidas/virtuales, rutinas y notas en M-Schema compacto, Markdown, JSON o Mermaid listo para cualquier asistente IA con 0 filas de datos y 0 contraseñas.',
  'helpCenter.mod.context.b1':
    'Sugerir IA (Graph-RAG SQLite): busca por descripción o en modo «Pegar SQL o código», elige qué elementos incluir con checkboxes individuales, sincroniza un presupuesto de tokens unificado (4k–128k) y filtra bases de datos por nombre, estado o marcador.',
  'helpCenter.mod.context.b2':
    'Relaciones detectadas (ideal para bases con pocas o sin FKs): descubre vínculos reales desde JOINs en SPs/vistas/consultas, PKs compartidas y nombres de clave; filtra por Padres FK, Hijas FK, Inferidas/JOIN o De SPs, agrega tablas faltantes de un SP en 1 clic, confirma relaciones virtuales persistentes o descarta falsos positivos.',
  'helpCenter.mod.context.b3':
    'Ahorro de tokens y precisión de dialecto: formato M-Schema compacto, reglas de dialecto SQL + versión del motor + intercalación automáticas, compresión de SPs («Resumen compacto» vs «Código SQL completo») y Barra de salud con pesos ~tok por elemento y eliminación rápida.',
  'helpCenter.mod.context.b4':
    'Recetas 1-clic, Objetivo/Reglas y Apps: aplica recetas rápidas (Consulta SQL segura, Depurar SP, Entender modelo, Revisar permisos), añade tu pregunta y reglas de negocio (o importa los activos y notas de una aplicación desde la pestaña Apps del Catálogo) y usa copia dividida automática (Parte 1/N) cuando el contexto supera tu presupuesto.',
  'helpCenter.mod.context.b5':
    'Privacidad verificable: anonimización de hosts activa por defecto (<SERVER_01>), redacción automática de secretos/hosts incluso en objetivo y reglas personalizadas, 0 filas y 0 contraseñas garantizadas, más inferencia opcional BYOK.',
  'helpCenter.mod.context.b6':
    'Presets reutilizables que conservan formato, modo de SPs, relaciones inferidas, presupuesto, objetivo y reglas de negocio.',
  'helpCenter.mod.context.caption':
    'Constructor de Contexto IA con buscador Graph-RAG, canasta de objetos y vista previa anonimizada.',

  'helpCenter.mod.bundles.title': '7. Paquetes de Equipo y Espacios',
  'helpCenter.mod.bundles.badge': '.tejonmap · Multi-workspace',
  'helpCenter.mod.bundles.summary':
    'Comparte catálogos, mapas, notas y consultas con tu equipo mediante archivos cifrados .tejonmap (AES-256-GCM + Argon2id) sin incluir jamás contraseñas ni claves API.',
  'helpCenter.mod.bundles.b1':
    'Importación segura con vista previa de diferencias (diff), verificación SHA-256 y protección anti-downgrade.',
  'helpCenter.mod.bundles.b2':
    'Dos modos de importación: crear un Espacio separado (sin tocar tus servidores locales; avisa si tienes notas sin guardar en Bitácora) o fusionar en tu espacio actual conservando servidores vinculados, jobs, metadatos locales y notas de dependencias cuando el paquete los omite o los trae vacíos.',
  'helpCenter.mod.bundles.b3':
    'Cambia entre espacios desde el selector superior de la barra lateral para revisar entornos de distintos clientes o equipos.',
  'helpCenter.mod.bundles.caption':
    'Modal de Paquete de Equipo para exportar e importar archivos cifrados .tejonmap.',

  'helpCenter.mod.updates.title': '8. Actualizaciones y Gobernanza TI',
  'helpCenter.mod.updates.badge': 'Ed25519 · SHA-256 · Políticas TI',
  'helpCenter.mod.updates.summary':
    'Mantén TejonMap actualizado con verificación criptográfica Ed25519 + SHA-256 de instaladores y soporte opcional para políticas corporativas de seguridad en Windows.',
  'helpCenter.mod.updates.b1':
    'Comprobación automática o manual contra GitHub Releases, mostrando notas de versión curadas en español e inglés.',
  'helpCenter.mod.updates.b2':
    'Descarga oficial con verificación obligatoria de firma digital Ed25519 (SHA256SUMS.txt.sig contra la clave pública incrustada) y hash SHA-256 antes de lanzar el asistente, con limpieza automática de temporales.',
  'helpCenter.mod.updates.b3':
    'Soporte para política TI corporativa (GPO/JSON): permite exigir TLS estricto, bloquear overrides AMBER, desactivar IA remota o pausar actualizaciones.',
  'helpCenter.mod.updates.caption':
    'Modal de Actualizaciones mostrando nueva versión disponible, notas de release y actualización verificada.',

  'helpCenter.mod.access.title': '9. Accesos & Cuentas',
  'helpCenter.mod.access.badge': 'Gobernanza · Custodia · Por objeto',
  'helpCenter.mod.access.summary':
    'Audita quién tiene acceso a cada servidor, base de datos, tabla, vista o procedimiento (SQL Server, PostgreSQL, MySQL y MariaDB) y registra la custodia cifrada de cada cuenta.',
  'helpCenter.mod.access.b1':
    'Clasificación automática por nivel de acceso (Admin, Escritura, Ejecución SP, Solo lectura) con filtros por rol heredado, sesiones activas, tipo y búsqueda en miles de cuentas.',
  'helpCenter.mod.access.b2':
    'Modo «Por objeto» («Quién tiene acceso») para ver exactamente qué cuentas alcanzan una tabla, vista o rutina (directo, vía rol, esquema/BD o DENY).',
  'helpCenter.mod.access.b3':
    'Registro cifrado de custodia y entrega (persona/equipo, área, ticket, fecha, propósito y notas), compartible en paquetes .tejonmap sin contraseñas.',
  'helpCenter.mod.access.b4':
    'Diagnóstico explícito de visibilidad con SQL mínimo recomendado cuando faltan permisos de catálogo, más exportación a CSV y Markdown.',
  'helpCenter.mod.access.b5':
    'Pestañas separadas «Cuentas», «Roles» y «Por objeto» con contadores totales/filtrados y opción para unificar credenciales repetidas manteniendo el desglose por base de datos.',
  'helpCenter.mod.access.caption':
    'Módulo Accesos & Cuentas con matriz de cuentas, nivel de acceso, registro de custodia y detalle de permisos.',

  'helpCenter.mod.history.title': '10. Historial & Cambios',
  'helpCenter.mod.history.badge': 'Líneas base · Diff · DESA vs. PROD',
  'helpCenter.mod.history.summary':
    'Congela líneas base inmutables de cualquier base de datos (tablas, columnas, FK, rutinas, permisos y notas; 0 filas de datos), compáralas contra el estado actual o cruza dos bases distintas.',
  'helpCenter.mod.history.b1':
    'Captura instantánea desde el catálogo local o re-escaneo solo lectura focalizado en esa única BD antes de congelarla.',
  'helpCenter.mod.history.b2':
    'Clasificación automática de Breaking Changes (Crítico / Atención / Informativo), diff SQL línea a línea de rutinas y detección de cambios en el SQL de vistas por hash de definición (con aviso cuando comparas líneas base anteriores sin hash), además de opciones para ignorar espacios, comentarios, esquemas o normalizar el nombre de cada BD.',
  'helpCenter.mod.history.b3':
    'Exporta reportes a Markdown, HTML autocontenido o JSON, o envía un resumen anonimizado directamente al Constructor de Contexto IA.',
  'helpCenter.mod.history.b4':
    'Las líneas base sobreviven a re-escaneos o eliminaciones de servidores y pueden incluirse opcionalmente en paquetes .tejonmap deduplicadas por SHA-256.',
  'helpCenter.mod.history.caption':
    'Módulo Historial & Cambios con líneas base inmutables, visor histórico de solo lectura y comparador de cambios.',
  'helpCenter.mod.applications.title': '11. Aplicaciones & Servicios',
  'helpCenter.mod.applications.badge': 'Portafolio · Multi-BD',
  'helpCenter.mod.applications.summary':
    'Agrupa en un solo lugar qué servidores, bases de datos, tablas, vistas, procedimientos, cuentas y sistemas externos utiliza cada aplicación, plataforma o servicio.',
  'helpCenter.mod.applications.b1':
    'Clasifica cada aplicación por tipo, entorno, criticidad, ciclo de vida, responsable, repositorio y etiquetas, con datos sensibles cifrados en local.',
  'helpCenter.mod.applications.b2':
    'Vincula activos multi-servidor con roles de uso (propietaria, lectura/escritura, ejecuta, autenticación) que sobreviven a re-escaneos.',
  'helpCenter.mod.applications.b3':
    'Pestaña «Descubrir sugerencias» 100 % offline que propone BDs, tablas, SPs y cuentas desde nombres, notas de Bitácora, custodia de cuentas y sesiones capturadas.',
  'helpCenter.mod.applications.b4':
    'Vista «Activos compartidos & Cobertura» para ver el radio de impacto compartido (2+ apps), el peso estimado deduplicado para planificar migraciones, detectar BDs sin aplicación, enviar la huella al Constructor IA o exportar ficha Markdown.',
  'helpCenter.mod.applications.caption':
    'Módulo Aplicaciones & Servicios con portafolio multi-BD, sugerencias offline y matriz de activos compartidos.',

  'helpCenter.mod.reports.title': '12. Reportes',
  'helpCenter.mod.reports.badge': 'HTML · CSV · Markdown · Presets',
  'helpCenter.mod.reports.summary':
    'Genera informes ejecutivos y técnicos 100 % offline con plantillas rápidas, reportes guardados, alcance granular, criterios configurables de limpieza y controles estrictos de privacidad.',
  'helpCenter.mod.reports.b1':
    'Tres plantillas integradas (Inventario Maestro, Ficha de Migración / Port y Cobertura y Limpieza) más reportes guardados para emitir informes recurrentes en un clic.',
  'helpCenter.mod.reports.b2':
    'Alcance combinado: todo el espacio, uno o varios servidores (con endpoint y conteo de BDs), bases exactas multiservidor, aplicación o grupo de favoritos, más filtros de estado, sin dueño y días sin uso (30, 60, 90 o 180).',
  'helpCenter.mod.reports.b3':
    'KPIs, columnas y criterios ajustables: elige indicadores del resumen ejecutivo y columnas tanto en inventario (Host / IP, Puerto, Instancia, Último uso, Lecturas / Escrituras, Rutinas, Sesiones) como en tablas pesadas («Sin usar (interno)» = Total − Datos − Índices − LOB/TOAST), con reglas y fórmula visibles de candidatas a limpieza y de log excesivo (Log − (Datos + Índices)).',
  'helpCenter.mod.reports.b4':
    'Bloques opcionales de riesgos de acceso multiservidor y tareas programadas con fallos, con exportación a HTML autocontenido (logo de TejonMap opcional y listo para imprimir a PDF), CSV con BOM UTF-8 por tabla y Markdown.',
  'helpCenter.mod.reports.b5':
    'Exportación selectiva y privacidad reforzada: exporta todas las secciones activas, un subconjunto o una sola sección (HTML/CSV/MD), consulta la guía rápida en pantalla o inclúyela en HTML/Markdown; al anonimizar también oculta el espacio de trabajo, los puertos y los hosts/cuentas dentro de errores de jobs, escapa HTML (< y >) en Markdown y entrecomilla valores con «;» en CSV.',
  'helpCenter.mod.reports.caption':
    'Módulo Reportes offline con plantillas, alcance granular y vista previa HTML/CSV/Markdown.',

  // Step-by-step processes
  'helpCenter.processes.title': 'Procesos paso a paso',
  'helpCenter.processes.lead':
    'Recetas prácticas para los flujos de trabajo más frecuentes en equipos de datos, desarrollo y arquitectura.',

  'helpCenter.proc.1.title': 'Proceso 1: Registrar, auditar y escanear tu primer servidor',
  'helpCenter.proc.1.goal': 'Meta: obtener un catálogo completo sin poner en riesgo producción.',
  'helpCenter.proc.1.s1': 'Abre Servidores & Seguridad y haz clic en «+ Agregar servidor».',
  'helpCenter.proc.1.s2': 'Ingresa motor (SQL Server, PostgreSQL, MySQL o MariaDB), host, puerto, TLS y tu cuenta tejonmap_ro.',
  'helpCenter.proc.1.s3': 'Haz clic en «Auditar (RO)»: confirma semáforo VERDE (si sale ÁMBAR, revisa el script RO recomendado o registra un override justificado).',
  'helpCenter.proc.1.s4': 'Presiona «Escanear» y espera a que el catálogo de bases, tablas, columnas, FK y rutinas termine de indexarse en local.',

  'helpCenter.proc.2.title': 'Proceso 2: Documentar un dominio crítico en Bitácora',
  'helpCenter.proc.2.goal': 'Meta: transformar esquemas técnicos en conocimiento compartido por el equipo.',
  'helpCenter.proc.2.s1': 'Navega a Bitácora y selecciona la base de datos que deseas documentar.',
  'helpCenter.proc.2.s2': 'Abre el árbol del catálogo o busca la tabla/SP clave con el atajo / o Ctrl+K.',
  'helpCenter.proc.2.s3': 'Redacta el propósito funcional, asigna un marcador (Crítico/Importante) y guarda la nota.',
  'helpCenter.proc.2.s4': 'Declara dependencias manuales hacia otras tablas o sistemas externos para enriquecer el contexto futuro.',

  'helpCenter.proc.3.title': 'Proceso 3: Ejecutar y exportar una consulta segura de solo lectura',
  'helpCenter.proc.3.goal': 'Meta: extraer evidencia operativa sin riesgo de modificar datos.',
  'helpCenter.proc.3.s1': 'Ve a Consultas SQL, elige servidor y base de datos destino.',
  'helpCenter.proc.3.s2': 'Escribe tu consulta SELECT o WITH; en SQL Server (no en PostgreSQL, MySQL ni MariaDB) puedes declarar antes variables locales (DECLARE @x …; SET @x = …). El AST Guard validará automáticamente que no haya escritura.',
  'helpCenter.proc.3.s3': 'Ejecuta con el límite de filas que elijas (hasta 10.000), revisa los resultados y guarda la consulta con etiquetas para reutilizarla.',
  'helpCenter.proc.3.s4': 'Haz clic en Exportar para generar CSV, TSV, JSON o Markdown eligiendo las columnas exactas.',

  'helpCenter.proc.4.title': 'Proceso 4: Generar contexto limpio para tu asistente IA',
  'helpCenter.proc.4.goal': 'Meta: acelerar análisis SQL y arquitectura con IA manteniendo 0 filas y 0 secretos.',
  'helpCenter.proc.4.s1': 'Abre Constructor Contexto IA y busca con Sugerir IA (por descripción o pegando SQL/código), o selecciona tablas, rutinas y aplicaciones completas desde el Catálogo.',
  'helpCenter.proc.4.s2': 'Marca solo los elementos sugeridos que necesites y abre «Relaciones detectadas» en la cesta para sumar Padres/Hijas FK, relaciones inferidas/JOIN o tablas faltantes de tus SPs en 1 clic.',
  'helpCenter.proc.4.s3': 'Elige una receta 1-clic (o formato M-Schema + SPs en Resumen compacto), añade tu objetivo y reglas de negocio si aplica, y revisa la barra de salud y la insignia verde de privacidad.',
  'helpCenter.proc.4.s4': 'Copia al portapapeles (o usa copia dividida Parte 1/N si supera el presupuesto), guarda como .md / .txt / .json / .mmd y crea un Preset reutilizable.',

  'helpCenter.proc.5.title': 'Proceso 5: Compartir conocimiento con Paquetes de Equipo (.tejonmap)',
  'helpCenter.proc.5.goal': 'Meta: entregar catálogos y documentación a un colega sin exponer credenciales.',
  'helpCenter.proc.5.s1': 'Haz clic en «Paquete de Equipo» en la barra lateral y elige Exportar.',
  'helpCenter.proc.5.s2': 'Define una contraseña temporal robusta (compártela por un canal distinto) y activa «Anonimizar hosts» si el destino es externo.',
  'helpCenter.proc.5.s3': 'Quien recibe el archivo .tejonmap lo abre en Importar, revisa el diff de cambios y elige «Espacio separado» o «Fusionar».',
  'helpCenter.proc.5.s4': 'Cambia entre espacios desde el selector superior de la barra lateral cuando necesites consultar ese catálogo.',

  'helpCenter.proc.6.title': 'Proceso 6: Ver qué forma una tabla y qué alimenta (linaje)',
  'helpCenter.proc.6.goal': 'Meta: saber qué bases y procedimientos importan de verdad alrededor de una tabla maestra (la «sábana»).',
  'helpCenter.proc.6.s1': 'Escanea el servidor (SQL Server, PostgreSQL, MySQL o MariaDB), abre Explorador y selecciona la tabla.',
  'helpCenter.proc.6.s2': 'En la tarjeta «Linaje», «Se forma por» lista los procedimientos, funciones y triggers que escriben en la tabla y de dónde toma los datos cada uno.',
  'helpCenter.proc.6.s3': '«Alimenta a» lista las rutinas que leen de la tabla y dónde escriben. En SQL Server, MySQL y MariaDB también se siguen las referencias a otras bases del mismo servidor.',
  'helpCenter.proc.6.s4': 'Si el escaneo pudo leer los jobs programados, cada rutina muestra qué job la dispara y cada cuánto.',
  'helpCenter.proc.6.s5': 'Ten presente el alcance: el linaje se deduce del código de las rutinas escaneadas, así que no sigue SQL dinámico, sinónimos, vistas ni cargas hechas por aplicaciones o ETL externos.',

  'helpCenter.proc.7.title': 'Proceso 7: Ver qué jobs fallan y cada cuánto corren los procedimientos',
  'helpCenter.proc.7.goal': 'Meta: detectar jobs programados que fallan y saber qué rutinas se usan de verdad.',
  'helpCenter.proc.7.s1': 'En SQL Server, la cuenta de escaneo necesita VIEW SERVER STATE para la frecuencia de los procedimientos, y SELECT sobre msdb.dbo.sysjobs, sysjobsteps y sysjobhistory para los jobs de SQL Server Agent y su historial.',
  'helpCenter.proc.7.s2': 'En PostgreSQL, la frecuencia requiere track_functions en pl o all y los jobs se leen de pg_cron (no guarda fecha de última ejecución de funciones). En MySQL y MariaDB, la frecuencia usa performance_schema (performance_schema=ON) y los eventos programados se leen de information_schema.EVENTS.',
  'helpCenter.proc.7.s3': 'Escanea el servidor, abre Explorador y selecciona la pestaña «Actividad & Último uso». Elige el servidor.',
  'helpCenter.proc.7.s4': 'Revisa ejecuciones, fallos, última ejecución y texto del último error de cada job, y cada cuánto corre cada procedimiento o función.',
  'helpCenter.proc.7.s5': 'Si falta un permiso, track_functions está apagado o pg_cron no está instalado, TejonMap no muestra una lista vacía: indica exactamente qué falta y muestra el comando para activarlo. El escaneo se completa igual.',

  'helpCenter.proc.8.title': 'Proceso 8: Ver quién tiene acceso a una tabla, vista o procedimiento',
  'helpCenter.proc.8.goal': 'Meta: saber qué cuentas pueden llegar a un objeto y por qué camino.',
  'helpCenter.proc.8.s1': 'Abre Accesos & Cuentas y elige el servidor.',
  'helpCenter.proc.8.s2': 'Cambia al modo «Por objeto».',
  'helpCenter.proc.8.s3': 'Elige la base de datos.',
  'helpCenter.proc.8.s4': 'Filtra la lista: elige tablas, vistas o procedimientos, o escribe parte del nombre.',
  'helpCenter.proc.8.s5': 'Haz clic en el objeto para ver las cuentas que tienen acceso.',
  'helpCenter.proc.8.s6': 'Lee cómo obtiene el acceso cada cuenta: directo sobre el objeto, a través de un rol, por un permiso sobre todo el esquema o toda la base, o DENY (una prohibición explícita).',
  'helpCenter.proc.8.s7': 'Otro camino: abre Bitácora, selecciona el objeto o la rutina y mira la sección «Quién tiene acceso».',
  'helpCenter.proc.8.s8': 'Ten presente el alcance: solo incluye los permisos explícitos captados en el último escaneo y los roles administradores integrados. No lista a los dueños de los objetos y, en PostgreSQL, no se capta el USAGE de los esquemas.',

  'helpCenter.proc.9.title': 'Proceso 9: Ver toda una base de datos en el mapa y sus relaciones',
  'helpCenter.proc.9.goal': 'Meta: tener a la vista todas las tablas de una base y sus relaciones FK (claves foráneas: los vínculos entre tablas).',
  'helpCenter.proc.9.s1': 'Abre Mapa de Arquitectura y pasa a «Nivel 3: ER Enfocado».',
  'helpCenter.proc.9.s2': 'Elige la base en «Base de datos:».',
  'helpCenter.proc.9.s3': 'Haz clic en «Ver toda la base».',
  'helpCenter.proc.9.s4': 'Si solo quieres una parte, usa «Marcar todas» / «Desmarcar todas» y deja marcadas las tablas que te interesan.',
  'helpCenter.proc.9.s5': 'Cambia de pestaña según lo que necesites: «Diagrama» dibuja las tablas, «Relaciones FK» lista todas las relaciones e «Impacto» muestra qué tablas apuntan a las elegidas y a cuáles apuntan ellas.',
  'helpCenter.proc.9.s6': 'Lee la línea de estado: dice si ves toda la base o solo una parte, y si la base no tiene ninguna relación FK.',
  'helpCenter.proc.9.s7': 'En bases muy grandes el diagrama dibuja solo las tablas más conectadas y lo avisa. Para ver todas las relaciones, usa la pestaña «Relaciones FK».',

  'helpCenter.proc.10.title': 'Proceso 10: Encontrar una cuenta entre miles',
  'helpCenter.proc.10.goal': 'Meta: llegar rápido a la cuenta que buscas en un servidor con muchas cuentas.',
  'helpCenter.proc.10.s1': 'Abre Accesos & Cuentas y elige el servidor.',
  'helpCenter.proc.10.s2': 'Escribe en el buscador parte de la cuenta, la persona, el área, el ticket, el rol, la base o la aplicación.',
  'helpCenter.proc.10.s3': 'Elige el tipo de cuenta en el selector «Todos los tipos»: logins, usuarios de base de datos o roles.',
  'helpCenter.proc.10.s4': 'Escribe un rol en «Rol heredado…» para ver solo las cuentas que lo heredan.',
  'helpCenter.proc.10.s5': 'Marca «Con sesiones activas» para ver solo las cuentas con sesiones vistas en el último escaneo.',
  'helpCenter.proc.10.s6': 'Cambia el orden en el selector «Orden: nivel de acceso»: por nombre, más permisos o más sesiones activas.',
  'helpCenter.proc.10.s7': 'Pulsa «Limpiar filtros» para volver a la lista completa.',
  'helpCenter.proc.10.s8': 'Exporta el reporte con «Exportar CSV» o «Exportar Markdown».',

  'helpCenter.proc.11.title': 'Proceso 11: Congelar una línea base y comparar cambios (o cruzar DESA vs. PROD)',
  'helpCenter.proc.11.goal': 'Meta: detectar cambios críticos antes o después de un despliegue sin tocar las bases productivas.',
  'helpCenter.proc.11.s1': 'Desde «Historial & Cambios» (o usando «Guardar línea base» en Explorador/Bitácora), elige servidor y BD, asigna etiqueta y categoría (ej. Pre-despliegue) y congela la línea base.',
  'helpCenter.proc.11.s2': 'Tras un despliegue o re-escaneo, haz clic en «Comparar con actual» sobre la línea base (o usa «Cruzar dos BDs (DESA vs. PROD)» para comparar dos bases distintas).',
  'helpCenter.proc.11.s3': 'Ajusta opciones según el caso: ignorar espacios, comentarios SQL, nombre de esquema o normalizar el nombre propio de cada BD.',
  'helpCenter.proc.11.s4': 'Revisa los KPIs clickables (Críticos, Atención, Informativos), el desglose por columna y el diff SQL línea a línea en Rutinas.',
  'helpCenter.proc.11.s5': 'Exporta el reporte en Markdown, HTML autocontenido o JSON, o pulsa «Enviar cambios al Constructor IA» para analizar el impacto con tu asistente.',
  'helpCenter.proc.12.title': 'Proceso 12: Trazar una cascada SQL multi-salto y efecto dominó',
  'helpCenter.proc.12.goal': 'Meta: saber exactamente qué triggers, SPs y tablas secundarias se modifican en cadena antes de tocar una tabla o rutina.',
  'helpCenter.proc.12.s1': 'En el Explorador, abre cualquier tabla, vista, procedimiento o trigger y selecciona la pestaña «Cascada multi-salto» dentro de la tarjeta de Linaje.',
  'helpCenter.proc.12.s2': 'Elige dirección («Impacto ↓», «Origen ↑» o «Ambas ⇅»), profundidad (1 a 6 saltos) y activa «Solo efecto dominó (escrituras)» para aislar modificaciones reales.',
  'helpCenter.proc.12.s3': 'Revisa los saltos agrupados por nivel, los avisos de SQL dinámico, rutinas cifradas o ciclos detectados.',
  'helpCenter.proc.12.s4': 'Pulsa «Ver grafo en Mapa» para abrir la cadena en el lienzo interactivo de Cascada SQL, centrar la vista en cualquier nodo o inspeccionar sus saltos entrantes/salientes.',
  'helpCenter.proc.12.s5': 'Usa «Enviar cadena al Constructor IA» para empaquetar toda la cascada (sin filas de datos) y pedir análisis o pruebas a tu asistente IA.',
  'helpCenter.proc.13.title': 'Proceso 13: Descartar BDs sin uso e identificar una BD desde el código fuente',
  'helpCenter.proc.13.goal': 'Meta: descubrir a qué base de datos real apunta un código fuente y descartar bases viejas o sin actividad en servidores con decenas de BDs.',
  'helpCenter.proc.13.s1': 'Escanea el servidor (sin leer filas de negocio) para capturar las fechas de último uso DML/DDL y la ventana desde el último arranque del motor.',
  'helpCenter.proc.13.s2': 'En el Explorador, abre la pestaña «Actividad & Último uso» → «Uso por BD», ordena por «Sin uso / más antiguas primero» o activa «Solo sin actividad».',
  'helpCenter.proc.13.s3': 'Marca la casilla «Tachar» en las bases que confirmes en desuso (o haz clic en una BD para revisar el último uso de cada una de sus tablas).',
  'helpCenter.proc.13.s4': 'Cambia a la pestaña «Identificar BD desde código» en el Explorador y pega nombres de tablas, columnas (o tabla.columna) y SPs tomados de tu repositorio.',
  'helpCenter.proc.13.s5': 'Revisa el ranking de bases candidatas por cobertura (%), fechas de último uso y tipos de dato exactos (PK, NULL, DEFAULT, CHECK/ENUM), ocultando las BDs ya tachadas.',
  'helpCenter.proc.14.title': 'Proceso 14: Mapear aplicaciones y servicios multi-BD y detectar activos compartidos',
  'helpCenter.proc.14.goal': 'Meta: saber exactamente qué bases, tablas, SPs y cuentas usa cada aplicación y qué activos comparten varias aplicaciones.',
  'helpCenter.proc.14.s1': 'Abre «Aplicaciones & Servicios» y pulsa «+ Nueva aplicación» para definir nombre, tipo, entorno, criticidad, responsable y etiquetas.',
  'helpCenter.proc.14.s2': 'Usa «+ Vincular activos» para elegir servidores, BDs, tablas/vistas, rutinas, cuentas o sistemas externos con su rol de uso.',
  'helpCenter.proc.14.s3': 'Abre la pestaña «Descubrir sugerencias» y pulsa «Analizar catálogo» para importar coincidencias desde tus notas de Bitácora, custodia de cuentas y sesiones.',
  'helpCenter.proc.14.s4': 'Cambia a «Activos compartidos & Cobertura» para revisar qué tablas/BDs son usadas por 2 o más aplicaciones y qué BDs aún no tienen dueño.',
  'helpCenter.proc.14.s5': 'Pulsa «+ Contexto IA» para cargar la huella completa de la aplicación en el Constructor IA o «Exportar MD» para generar su ficha técnica.',
  'helpCenter.proc.15.title': 'Proceso 15: Generar y guardar un reporte ejecutivo o técnico',
  'helpCenter.proc.15.goal': 'Meta: producir informes claros de inventario, migración, limpieza o riesgos en pocos clics y 100 % offline.',
  'helpCenter.proc.15.s1': 'Abre «Reportes» en la barra lateral y elige una plantilla rápida (Inventario Maestro, Ficha de Migración / Port o Cobertura y Limpieza) o carga un reporte guardado.',
  'helpCenter.proc.15.s2': 'En «Alcance», selecciona todo el espacio, uno o varios servidores, bases exactas combinadas entre servidores, una aplicación o un grupo de favoritos; añade filtros de estado, sin dueño o días mínimos sin uso.',
  'helpCenter.proc.15.s3': 'En «Secciones y columnas», activa los bloques necesarios (incluido riesgos de acceso o tareas con fallos), marca columnas como Host / IP, Puerto, Instancia o Último uso y ajusta los criterios de candidatas a limpieza si aplica.',
  'helpCenter.proc.15.s4': 'En «Identidad y privacidad», edita título o proyecto, decide si incluyes el logo de TejonMap y activa la anonimización de hosts, IPs y cuentas (obligatoria si tu política TI lo exige).',
  'helpCenter.proc.15.s5': 'Oculta la configuración si necesitas vista previa a ancho completo, guarda el preset para reutilizarlo y exporta en HTML (listo para imprimir a PDF), CSV (elige la tabla) o Markdown.',

  // Glossary A-Z
  'helpCenter.glossary.title': 'Glosario A–Z',
  'helpCenter.glossary.lead':
    'Definiciones claras de los conceptos técnicos, de seguridad y de arquitectura usados en TejonMap.',
  'helpCenter.gloss.dmlDdl.term': 'Actividad DML vs. DDL',
  'helpCenter.gloss.dmlDdl.def':
    'DML (Data Manipulation Language) indica lecturas y escrituras de filas (SELECT/INSERT/UPDATE/DELETE) medidas por estadísticas del motor sin leer datos de usuario. DDL (Data Definition Language) indica cuándo se creó o alteró la estructura de una tabla, vista o rutina (CREATE/ALTER).',
  'helpCenter.gloss.amber.term': 'ÁMBAR (Semáforo de auditoría)',
  'helpCenter.gloss.amber.def':
    'Estado intermedio detectado cuando la cuenta tiene permisos mayores a solo lectura estricta (sin llegar a sysadmin/superuser). Requiere corregir permisos o autorizar un override auditable.',
  'helpCenter.gloss.argon2id.term': 'Argon2id',
  'helpCenter.gloss.argon2id.def':
    'Función moderna de derivación de claves resistente a ataques por GPU/ASIC utilizada por TejonMap para proteger la Frase Maestra y los paquetes cifrados .tejonmap.',
  'helpCenter.gloss.astGuard.term': 'AST Guard (Firewall SQL)',
  'helpCenter.gloss.astGuard.def':
    'Analizador sintáctico local que inspecciona cada consulta antes de enviarla al motor y bloquea cualquier sentencia de escritura, DDL, EXEC o múltiples sentencias encadenadas.',
  'helpCenter.gloss.bitacora.term': 'Bitácora de Catálogo',
  'helpCenter.gloss.bitacora.def':
    'Módulo central donde el equipo documenta propósito de negocio, reglas, marcadores de criticidad y dependencias manuales sobre servidores, bases, tablas, columnas y rutinas.',
  'helpCenter.gloss.breakingChange.term': 'Breaking Change (Cambio crítico)',
  'helpCenter.gloss.breakingChange.def':
    'Cambio en el esquema, firma de rutina o permisos capaz de romper aplicaciones existentes (ej. eliminar una tabla/columna, cambiar un tipo de dato, endurecer a NOT NULL o revocar un permiso).',
  'helpCenter.gloss.bundle.term': 'Bundle (.tejonmap)',
  'helpCenter.gloss.bundle.def':
    'Archivo cifrado (AES-256-GCM + Argon2id) con verificación SHA-256 que empaqueta catálogos, mapas, notas y consultas para compartir entre colegas. Nunca incluye contraseñas ni API keys.',
  'helpCenter.gloss.byok.term': 'BYOK (Bring Your Own Key)',
  'helpCenter.gloss.byok.def':
    'Modelo opcional donde conectas tu propio proveedor IA compatible con OpenAI (OpenAI, Azure OpenAI, Ollama local, etc.) guardando tu clave cifrada en Windows DPAPI.',
  'helpCenter.gloss.cascade.term': 'Cascada SQL (Multi-salto)',
  'helpCenter.gloss.cascade.def':
    'Grafo dirigido de hasta 6 saltos que conecta tablas, triggers, procedimientos y funciones mostrando cómo una operación se propaga paso a paso dentro de una o varias bases de datos.',
  'helpCenter.gloss.deny.term': 'DENY',
  'helpCenter.gloss.deny.def': 'En SQL Server, prohibición explícita de un permiso: la cuenta lo tiene vedado aunque lo reciba por otra vía, por ejemplo a través de un rol. PostgreSQL, MySQL y MariaDB no tienen DENY.',
  'helpCenter.gloss.dpapi.term': 'DPAPI (Windows Data Protection API)',
  'helpCenter.gloss.dpapi.def':
    'Mecanismo nativo de Windows que cifra credenciales vinculándolas al perfil del usuario actual del sistema operativo, evitando contraseñas en texto plano.',
  'helpCenter.gloss.domino.term': 'Efecto dominó (Solo escrituras)',
  'helpCenter.gloss.domino.def':
    'Modo de la Cascada SQL que filtra únicamente los saltos que modifican datos o disparan lógica encadenada (triggers, llamadas entre SPs y escrituras INSERT/UPDATE/DELETE/MERGE), omitiendo lecturas pasivas.',
  'helpCenter.gloss.ed25519.term': 'Firma digital Ed25519',
  'helpCenter.gloss.ed25519.def':
    'Firma criptográfica asimétrica que acompaña cada publicación oficial (SHA256SUMS.txt.sig). TejonMap la verifica contra la clave pública incrustada antes de descargar o ejecutar cualquier actualización.',
  'helpCenter.gloss.fdw.term': 'FDW (Foreign Data Wrapper)',
  'helpCenter.gloss.fdw.def':
    'Extensión de PostgreSQL (como postgres_fdw) que permite consultar tablas en servidores externos. TejonMap los detecta y grafica automáticamente en el Mapa de Arquitectura.',
  'helpCenter.gloss.firewall.term': 'Firewall de Solo Lectura (4 capas)',
  'helpCenter.gloss.firewall.def':
    'Protección en profundidad: (1) auditoría previa de privilegios RO, (2) AST Guard de consultas, (3) sesión/transacción READ ONLY en el motor y (4) timeouts más límite estricto de filas.',
  'helpCenter.gloss.graphRag.term': 'Graph-RAG (Contexto Inteligente)',
  'helpCenter.gloss.graphRag.def':
    'Búsqueda local sobre el catálogo SQLite (por descripción o pegando SQL/código) que combina coincidencia textual con vecinos FK, relaciones virtuales/JOIN, claves compartidas y rutinas referenciadas dentro de tu presupuesto de tokens.',
  'helpCenter.gloss.appFootprint.term': 'Huella de aplicación',
  'helpCenter.gloss.appFootprint.def':
    'Conjunto de servidores, bases de datos, tablas, vistas, rutinas, cuentas y sistemas externos vinculados a una aplicación o servicio en TejonMap, con visibilidad de activos compartidos con otras apps.',
  'helpCenter.gloss.inactivity.term': 'Inactividad / Último uso',
  'helpCenter.gloss.inactivity.def':
    'Evaluación confiable del uso real de cada BD sin leer filas: cuenta los días hasta la fecha del escaneo (y desde su creación si es reciente), excluye lecturas del propio escaneo en PostgreSQL, marca Sin datos ante AUTO_CLOSE o sin contadores de lectura (performance_schema apagado), conserva fechas tras reinicios y clasifica en Activa, Sin uso · N días, Con actividad, Ventana corta o Sin datos antes de proponer una baja.',
  'helpCenter.gloss.lineage.term': 'Linaje',
  'helpCenter.gloss.lineage.def': 'Vista del Explorador que muestra qué rutinas forman una tabla (escriben en ella), de dónde toman los datos y a qué alimenta. Se deduce del código de las rutinas escaneadas.',
  'helpCenter.gloss.baseline.term': 'Línea base (Baseline)',
  'helpCenter.gloss.baseline.def':
    'Fotografía inmutable, comprimida y cifrada de los metadatos de una base de datos (0 filas de datos), completamente aislada del catálogo actual para auditar o comparar cambios en el tiempo.',
  'helpCenter.gloss.linkedServer.term': 'Linked Server',
  'helpCenter.gloss.linkedServer.def':
    'Objeto de SQL Server que conecta una instancia con otra base o motor externo. TejonMap cataloga sus vínculos para revelar dependencias ocultas entre servidores.',
  'helpCenter.gloss.mschema.term': 'M-Schema compacto',
  'helpCenter.gloss.mschema.def':
    'Formato estructurado y ultra compacto de esquema para asistentes IA que conserva columnas, tipos, PKs, notas, FKs, relaciones inferidas y reglas del dialecto SQL consumiendo muchos menos tokens que Markdown.',
  'helpCenter.gloss.override.term': 'Override ÁMBAR',
  'helpCenter.gloss.override.def':
    'Excepción controlada (solo sesión o temporal por horas) que permite escanear un servidor en estado ÁMBAR dejando registro obligatorio de motivo, actor, ticket y huella SHA-256.',
  'helpCenter.gloss.pgCron.term': 'pg_cron',
  'helpCenter.gloss.pgCron.def': 'Extensión de PostgreSQL que programa jobs (tareas que corren solas a una hora fija) dentro de la base de datos. TejonMap lee de ahí los jobs programados y sus fallos.',
  'helpCenter.gloss.policy.term': 'Política TI Corporativa',
  'helpCenter.gloss.policy.def':
    'Archivo o configuración administrada por Seguridad TI que impone reglas no modificables por el usuario (ej. TLS estricto, bloqueo de IA remota o de overrides ÁMBAR).',
  'helpCenter.gloss.preset.term': 'Preset de Contexto',
  'helpCenter.gloss.preset.def':
    'Selección guardada de tablas, rutinas, formato (M-Schema/Markdown/JSON/Mermaid), modo de SPs, presupuesto, objetivo y reglas de negocio que puedes regenerar en un clic.',
  'helpCenter.gloss.principal.term': 'Principal (Login / Usuario / Rol)',
  'helpCenter.gloss.principal.def':
    'Identidad de seguridad en SQL Server, PostgreSQL, MySQL o MariaDB (login de servidor, cuenta usuario@host, usuario de base o rol) cuyos permisos directos y heredados se auditan en Accesos & Cuentas y el Explorador.',
  'helpCenter.gloss.virtualFk.term': 'Relación virtual / inferida',
  'helpCenter.gloss.virtualFk.def':
    'Vínculo entre tablas detectado offline por TejonMap a partir de JOINs en SPs, vistas o consultas guardadas, PKs compartidas o coincidencia de claves en bases sin FKs declaradas. Puede confirmarse para persistir en el catálogo y viajar en paquetes .tejonmap.',
  'helpCenter.gloss.reports.term': 'Reportes offline (Presets)',
  'helpCenter.gloss.reports.def':
    'Informes HTML, CSV y Markdown generados 100 % en local con alcance granular, logo opcional, criterios ajustables de limpieza, riesgos de acceso, tareas con fallos y configuraciones guardables en un clic.',
  'helpCenter.gloss.rojo.term': 'ROJO (Bloqueo estricto)',
  'helpCenter.gloss.rojo.def':
    'Estado de auditoría asignado a cuentas con privilegios máximos (sysadmin, superuser, db_owner global). TejonMap bloquea el escaneo sin excepción para proteger producción.',
  'helpCenter.gloss.sha256.term': 'Cadena SHA-256 (Auditoría e Instalador)',
  'helpCenter.gloss.sha256.def':
    'Huella criptográfica usada tanto para detectar alteraciones en el registro local de auditoría como, junto con la firma Ed25519, para verificar la integridad del instalador antes de actualizar.',
  'helpCenter.gloss.tejonmapRo.term': 'tejonmap_ro',
  'helpCenter.gloss.tejonmapRo.def':
    'Nombre convencional de la cuenta recomendada de solo lectura con privilegios mínimos de metadatos (VIEW ANY DEFINITION en SQL Server, pg_read_all_stats en PostgreSQL o SELECT, SHOW VIEW y PROCESS en MySQL/MariaDB) generada por TejonMap.',
  'helpCenter.gloss.trackFunctions.term': 'track_functions',
  'helpCenter.gloss.trackFunctions.def': 'Ajuste del servidor PostgreSQL que cuenta cuántas veces se ejecuta cada función. Debe estar en pl o all para que TejonMap muestre la frecuencia; en none no cuenta nada.',
  'helpCenter.gloss.vault.term': 'Bóveda Local (Frase Maestra)',
  'helpCenter.gloss.vault.def':
    'Protección criptográfica opcional del catálogo SQLite local. Al activarla, también cifra las contraseñas de servidores guardadas y claves de IA dentro de la bóveda (eliminándolas del Administrador de Credenciales de Windows) para que ningún otro programa pueda leerlas mientras está bloqueada.',
  'helpCenter.gloss.matView.term': 'Vista materializada',
  'helpCenter.gloss.matView.def': 'Vista de PostgreSQL que guarda su resultado como si fuera una tabla, en lugar de calcularlo cada vez. En la Bitácora lleva la marca «MAT». En SQL Server, las vistas indexadas se muestran como vistas normales.',
  'helpCenter.gloss.workspace.term': 'Workspace (Espacio de trabajo)',
  'helpCenter.gloss.workspace.def':
    'Contenedor aislado de servidores, mapas y bitácoras dentro de TejonMap. Permite mantener tu espacio local separado de paquetes .tejonmap importados de otros equipos.',

  // Shortcuts
  'helpCenter.shortcuts.title': 'Atajos de teclado',
  'helpCenter.shortcuts.lead': 'Acelera tu navegación diaria sin despegar las manos del teclado.',
  'helpCenter.shortcuts.s1Key': '/  o  Ctrl + K',
  'helpCenter.shortcuts.s1Desc': 'Enfoca instantáneamente la búsqueda en Bitácora o Explorador.',
  'helpCenter.shortcuts.s2Key': 'Esc',
  'helpCenter.shortcuts.s2Desc': 'Cierra el modal activo, el visor ampliado de capturas o limpia filtros.',
  'helpCenter.shortcuts.s3Key': 'Ctrl + Enter',
  'helpCenter.shortcuts.s3Desc': 'Ejecuta la consulta activa en Consultas SQL; en Bitácora guarda la descripción.',
  'helpCenter.shortcuts.s4Key': 'Rueda + Arrastre',
  'helpCenter.shortcuts.s4Desc': 'Haz zoom y desplázate libremente por el lienzo del Mapa de Arquitectura.',

  // Troubleshooting
  'helpCenter.trouble.title': 'Solución de problemas frecuentes',
  'helpCenter.trouble.lead': 'Causas habituales y cómo resolverlas en minutos.',
  'helpCenter.trouble.q1': 'El servidor aparece en estado ROJO y no me deja escanear',
  'helpCenter.trouble.a1':
    'La cuenta configurada es sysadmin (SQL Server) o superuser (PostgreSQL). Por diseño TejonMap nunca escanea con cuentas administrativas. Genera el script tejonmap_ro desde la tarjeta del servidor, crea el login de solo lectura y actualiza las credenciales.',
  'helpCenter.trouble.q2': 'El servidor aparece en estado ÁMBAR',
  'helpCenter.trouble.a2':
    'La cuenta hereda permisos de escritura o roles amplios. Lo ideal es restringirla con el script tejonmap_ro; si trabajas en un entorno heredado donde no puedes crear logins, usa «Autorizar override ÁMBAR» indicando motivo y ticket (si tu política TI lo permite).',
  'helpCenter.trouble.q3': 'Error de certificado TLS al conectar a un servidor interno',
  'helpCenter.trouble.a3':
    'Si el servidor usa un certificado autofirmado interno, activa «Confiar en certificado del servidor» en la edición del servidor (salvo que exista una política TI que exija TLS estricto, en cuyo caso instala la CA corporativa en Windows).',
  'helpCenter.trouble.q4': 'Olvidé mi Frase Maestra de la bóveda local',
  'helpCenter.trouble.a4':
    'Por seguridad, la Frase Maestra nunca se guarda ni se puede recuperar. Si no la recuerdas ni tienes un respaldo .tejonmap, deberás respaldar o retirar el archivo de catálogo en %APPDATA%\\TejonMap para inicializar una bóveda nueva.',
  'helpCenter.trouble.q5': 'No puedo comprobar actualizaciones o la opción aparece bloqueada',
  'helpCenter.trouble.a5':
    'Si una VPN corporativa provoca límite de API (HTTP 403) en GitHub, TejonMap usa automáticamente una vía oficial de respaldo sin perder la verificación SHA-256. Si sigue bloqueado, revisa si existe una Política TI o proxy bloqueando github.com y descarga el instalador oficial desde GitHub Releases.',
  'helpCenter.trouble.q6': 'Accesos & Cuentas solo muestra mi cuenta o indica visibilidad parcial',
  'helpCenter.trouble.a6':
    'Ocurre cuando la cuenta de solo lectura no tiene permiso de metadatos de servidor: en SQL Server requiere VIEW ANY DEFINITION (y VIEW SERVER STATE para sesiones), y en MySQL/MariaDB requiere SELECT sobre mysql.*. TejonMap muestra el SQL mínimo exacto dentro del aviso de visibilidad.',
} as const
