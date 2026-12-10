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
  'helpCenter.tocModules': 'Módulos (8 guías)',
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

  // Getting started
  'helpCenter.start.title': 'Primeros pasos',
  'helpCenter.start.lead':
    'TejonMap se ejecuta 100% en tu equipo Windows 10/11 (x64) sin nube obligatoria. Todo el catálogo se guarda cifrado localmente y la app nunca ejecuta sentencias de escritura contra tus servidores.',
  'helpCenter.start.card1Title': '1. Instalación y datos locales',
  'helpCenter.start.card1Body':
    'El instalador oficial instala el binario por usuario en %LOCALAPPDATA%\\Programs\\TejonMap sin requerir permisos de administrador. Tu catálogo cifrado (SQLite) y bitácora viven en %APPDATA%\\TejonMap y se conservan intactos al actualizar.',
  'helpCenter.start.card2Title': '2. Aviso AS-IS y bóveda cifrada',
  'helpCenter.start.card2Body':
    'Al iniciar por primera vez aceptas el aviso AS-IS y puedes configurar una Frase Maestra opcional (Argon2id + AES-256-GCM). Las contraseñas de servidores y claves API se protegen con Windows DPAPI.',
  'helpCenter.start.card3Title': '3. Cuenta dedicada tejonmap_ro',
  'helpCenter.start.card3Body':
    'Recomendamos crear un login dedicado de solo lectura (por ejemplo tejonmap_ro) con VIEW ANY DEFINITION en SQL Server o pg_read_all_stats en PostgreSQL. Desde Servidores puedes generar el script SQL listo para ejecutar.',
  'helpCenter.start.card4Title': '4. Actualizaciones verificadas',
  'helpCenter.start.card4Body':
    'TejonMap verifica nuevas versiones en GitHub Releases y comprueba el hash SHA-256 antes de ejecutar el instalador. Al actualizar, limpia automáticamente los instaladores temporales.',

  // Modules section header
  'helpCenter.modules.title': 'Guía visual por módulo',
  'helpCenter.modules.lead':
    'Cada vista de TejonMap cumple un rol concreto dentro del ciclo de descubrimiento, documentación y colaboración. Haz clic en cualquier captura para inspeccionarla a pantalla completa.',

  // 8 Module Guides
  'helpCenter.mod.servers.title': '1. Servidores & Seguridad',
  'helpCenter.mod.servers.badge': 'Firewall RO · Semáforo',
  'helpCenter.mod.servers.summary':
    'Registra instancias SQL Server (2008 R2–2022) y PostgreSQL (11–17), ejecuta la auditoría de solo lectura antes de escanear y consulta el registro inmutable de auditoría.',
  'helpCenter.mod.servers.b1':
    'Semáforo de cumplimiento: VERDE (cuenta RO estricta, lista para escanear), ÁMBAR (permisos elevados: exige override temporal/sesión con motivo y ticket opcional) o ROJO (sysadmin/superuser: bloqueado por seguridad).',
  'helpCenter.mod.servers.b2':
    'Generador de script tejonmap_ro: copia el DDL mínimo necesario para SQL Server o PostgreSQL directo desde cada tarjeta.',
  'helpCenter.mod.servers.b3':
    'Escaneo seguro con progreso en vivo, cancelación inmediata y registro de auditoría encadenado con SHA-256.',
  'helpCenter.mod.servers.caption':
    'Vista Servidores & Seguridad mostrando instancias auditadas en VERDE, filtros por semáforo y acceso al script tejonmap_ro.',

  'helpCenter.mod.map.title': '2. Mapa de Arquitectura',
  'helpCenter.mod.map.badge': 'Topología · 3 niveles',
  'helpCenter.mod.map.summary':
    'Visualiza cómo se conectan servidores, bases de datos y tablas mediante Linked Servers, Foreign Data Wrappers (FDW), claves foráneas y enlaces manuales.',
  'helpCenter.mod.map.b1':
    'Navegación multinivel: Nivel 1 (Servidores y enlaces externos), Nivel 2 (Bases de datos) y Nivel 3 (Tablas, vistas y FK).',
  'helpCenter.mod.map.b2':
    'Distingue visualmente conexiones detectadas del motor (línea continua) frente a enlaces documentados manualmente (línea punteada).',
  'helpCenter.mod.map.b3':
    'Exporta diagramas o agrega nodos clave directamente al Constructor de Contexto IA.',
  'helpCenter.mod.map.caption':
    'Mapa topológico interactivo con nodos SQL Server, PostgreSQL y relaciones entre motores.',

  'helpCenter.mod.explorer.title': '3. Explorador & Permisos',
  'helpCenter.mod.explorer.badge': 'Esquema · Matriz de accesos',
  'helpCenter.mod.explorer.summary':
    'Inspecciona tablas, columnas, tipos de datos, llaves primarias/foráneas, procedimientos almacenados y la matriz de permisos efectivos por usuario o por objeto.',
  'helpCenter.mod.explorer.b1':
    'Búsqueda instantánea offline sobre nombres de objetos, columnas y definiciones SQL.',
  'helpCenter.mod.explorer.b2':
    'Análisis de impacto: descubre qué procedimientos almacenados o funciones leen o escriben una tabla o columna específica.',
  'helpCenter.mod.explorer.b3':
    'Auditoría de privilegios: consulta «¿A qué accede este login?» o «¿Quién tiene acceso a esta tabla?» incluyendo herencia de roles.',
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
  'helpCenter.mod.queries.caption':
    'Consultas SQL (solo lectura) con biblioteca guardada, editor SQL protegido y vista de resultados.',

  'helpCenter.mod.context.title': '6. Constructor de Contexto IA',
  'helpCenter.mod.context.badge': 'Graph-RAG · Privacidad',
  'helpCenter.mod.context.summary':
    'Empaqueta el esquema exacto, relaciones FK, rutinas y notas de Bitácora en Markdown, JSON o Mermaid listo para cualquier asistente IA sin exponer datos de filas ni credenciales.',
  'helpCenter.mod.context.b1':
    'Contexto Inteligente (Graph-RAG SQLite): escribe una pregunta de negocio y TejonMap sugiere tablas relevantes + 1 salto de llaves foráneas + SPs dentro de tu presupuesto de tokens.',
  'helpCenter.mod.context.b2':
    'Anonimización de hosts activa por defecto (<SERVER_01>), 0 filas de datos y 0 contraseñas garantizadas en cada vista previa.',
  'helpCenter.mod.context.b3':
    'Guarda presets reutilizables (ej. «Cierre Contable») o usa tu propio proveedor IA (BYOK) para inferir borradores de documentación.',
  'helpCenter.mod.context.caption':
    'Constructor de Contexto IA con buscador Graph-RAG, canasta de objetos y vista previa anonimizada.',

  'helpCenter.mod.bundles.title': '7. Paquetes de Equipo y Espacios',
  'helpCenter.mod.bundles.badge': '.tejonmap · Multi-workspace',
  'helpCenter.mod.bundles.summary':
    'Comparte catálogos, mapas, notas y consultas con tu equipo mediante archivos cifrados .tejonmap (AES-256-GCM + Argon2id) sin incluir jamás contraseñas ni claves API.',
  'helpCenter.mod.bundles.b1':
    'Importación segura con vista previa de diferencias (diff), verificación SHA-256 y protección anti-downgrade.',
  'helpCenter.mod.bundles.b2':
    'Dos modos de importación: crear un Espacio separado (sin tocar tus servidores locales) o fusionar en tu espacio actual con política de conflictos.',
  'helpCenter.mod.bundles.b3':
    'Cambia entre espacios desde el selector superior de la barra lateral para revisar entornos de distintos clientes o equipos.',
  'helpCenter.mod.bundles.caption':
    'Modal de Paquete de Equipo para exportar e importar archivos cifrados .tejonmap.',

  'helpCenter.mod.updates.title': '8. Actualizaciones y Gobernanza TI',
  'helpCenter.mod.updates.badge': 'SHA-256 · Políticas TI',
  'helpCenter.mod.updates.summary':
    'Mantén TejonMap actualizado con verificación criptográfica de instaladores y soporte opcional para políticas corporativas de seguridad en Windows.',
  'helpCenter.mod.updates.b1':
    'Comprobación automática o manual contra GitHub Releases, mostrando notas de versión curadas en español e inglés.',
  'helpCenter.mod.updates.b2':
    'Descarga oficial con verificación SHA-256 obligatoria antes de lanzar el asistente de actualización y limpieza automática de temporales.',
  'helpCenter.mod.updates.b3':
    'Soporte para política TI corporativa (GPO/JSON): permite exigir TLS estricto, bloquear overrides AMBER, desactivar IA remota o pausar actualizaciones.',
  'helpCenter.mod.updates.caption':
    'Modal de Actualizaciones mostrando nueva versión disponible, notas de release y actualización verificada.',

  // 5 Step-by-step processes
  'helpCenter.processes.title': 'Procesos paso a paso',
  'helpCenter.processes.lead':
    'Recetas prácticas para los flujos de trabajo más frecuentes en equipos de datos, desarrollo y arquitectura.',

  'helpCenter.proc.1.title': 'Proceso 1: Registrar, auditar y escanear tu primer servidor',
  'helpCenter.proc.1.goal': 'Meta: obtener un catálogo completo sin poner en riesgo producción.',
  'helpCenter.proc.1.s1': 'Abre Servidores & Seguridad y haz clic en «+ Agregar servidor».',
  'helpCenter.proc.1.s2': 'Ingresa motor (SQL Server o PostgreSQL), host, puerto, TLS y tu cuenta tejonmap_ro.',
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
  'helpCenter.proc.3.s2': 'Escribe tu consulta SELECT o WITH; en SQL Server puedes declarar antes variables locales (DECLARE @x …; SET @x = …). El AST Guard validará automáticamente que no haya escritura.',
  'helpCenter.proc.3.s3': 'Ejecuta con el límite de filas deseado, revisa los resultados y guarda la consulta con etiquetas para reutilizarla.',
  'helpCenter.proc.3.s4': 'Haz clic en Exportar para generar CSV, TSV, JSON o Markdown eligiendo las columnas exactas.',

  'helpCenter.proc.4.title': 'Proceso 4: Generar contexto limpio para tu asistente IA',
  'helpCenter.proc.4.goal': 'Meta: acelerar análisis SQL y arquitectura con IA manteniendo 0 filas y 0 secretos.',
  'helpCenter.proc.4.s1': 'Abre Constructor Contexto IA y escribe tu pregunta en Contexto Inteligente (Graph-RAG) o agrega tablas desde el panel inferior.',
  'helpCenter.proc.4.s2': 'Activa «Incluir vecinos FK (1 salto)» y «Incluir SPs/funciones que referencian» para capturar relaciones clave.',
  'helpCenter.proc.4.s3': 'Verifica la insignia verde «0 filas de datos · 0 contraseñas · Anonimización: ACTIVO» y revisa el presupuesto de tokens.',
  'helpCenter.proc.4.s4': 'Copia al portapapeles o guarda como archivo .md / .json / .mmd, y guarda un Preset si lo usarás cada mes.',

  'helpCenter.proc.5.title': 'Proceso 5: Compartir conocimiento con Paquetes de Equipo (.tejonmap)',
  'helpCenter.proc.5.goal': 'Meta: entregar catálogos y documentación a un colega sin exponer credenciales.',
  'helpCenter.proc.5.s1': 'Haz clic en «Paquete de Equipo» en la barra lateral y elige Exportar.',
  'helpCenter.proc.5.s2': 'Define una contraseña temporal robusta (compártela por un canal distinto) y activa «Anonimizar hosts» si el destino es externo.',
  'helpCenter.proc.5.s3': 'Quien recibe el archivo .tejonmap lo abre en Importar, revisa el diff de cambios y elige «Espacio separado» o «Fusionar».',
  'helpCenter.proc.5.s4': 'Cambia entre espacios desde el selector superior de la barra lateral cuando necesites consultar ese catálogo.',

  // Glossary A-Z
  'helpCenter.glossary.title': 'Glosario A–Z',
  'helpCenter.glossary.lead':
    'Definiciones claras de los conceptos técnicos, de seguridad y de arquitectura usados en TejonMap.',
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
  'helpCenter.gloss.bundle.term': 'Bundle (.tejonmap)',
  'helpCenter.gloss.bundle.def':
    'Archivo cifrado (AES-256-GCM + Argon2id) con verificación SHA-256 que empaqueta catálogos, mapas, notas y consultas para compartir entre colegas. Nunca incluye contraseñas ni API keys.',
  'helpCenter.gloss.byok.term': 'BYOK (Bring Your Own Key)',
  'helpCenter.gloss.byok.def':
    'Modelo opcional donde conectas tu propio proveedor IA compatible con OpenAI (OpenAI, Azure OpenAI, Ollama local, etc.) guardando tu clave cifrada en Windows DPAPI.',
  'helpCenter.gloss.dpapi.term': 'DPAPI (Windows Data Protection API)',
  'helpCenter.gloss.dpapi.def':
    'Mecanismo nativo de Windows que cifra credenciales vinculándolas al perfil del usuario actual del sistema operativo, evitando contraseñas en texto plano.',
  'helpCenter.gloss.fdw.term': 'FDW (Foreign Data Wrapper)',
  'helpCenter.gloss.fdw.def':
    'Extensión de PostgreSQL (como postgres_fdw) que permite consultar tablas en servidores externos. TejonMap los detecta y grafica automáticamente en el Mapa de Arquitectura.',
  'helpCenter.gloss.firewall.term': 'Firewall de Solo Lectura (4 capas)',
  'helpCenter.gloss.firewall.def':
    'Protección en profundidad: (1) auditoría previa de privilegios RO, (2) AST Guard de consultas, (3) sesión/transacción READ ONLY en el motor y (4) timeouts más límite estricto de filas.',
  'helpCenter.gloss.graphRag.term': 'Graph-RAG (Contexto Inteligente)',
  'helpCenter.gloss.graphRag.def':
    'Búsqueda local sobre el catálogo SQLite que combina coincidencia textual con saltos de 1 nivel por llaves foráneas (FK) y rutinas referenciadas para armar el mejor contexto IA.',
  'helpCenter.gloss.linkedServer.term': 'Linked Server',
  'helpCenter.gloss.linkedServer.def':
    'Objeto de SQL Server que conecta una instancia con otra base o motor externo. TejonMap cataloga sus vínculos para revelar dependencias ocultas entre servidores.',
  'helpCenter.gloss.override.term': 'Override ÁMBAR',
  'helpCenter.gloss.override.def':
    'Excepción controlada (solo sesión o temporal por horas) que permite escanear un servidor en estado ÁMBAR dejando registro obligatorio de motivo, actor, ticket y huella SHA-256.',
  'helpCenter.gloss.policy.term': 'Política TI Corporativa',
  'helpCenter.gloss.policy.def':
    'Archivo o configuración administrada por Seguridad TI que impone reglas no modificables por el usuario (ej. TLS estricto, bloqueo de IA remota o de overrides ÁMBAR).',
  'helpCenter.gloss.preset.term': 'Preset de Contexto',
  'helpCenter.gloss.preset.def':
    'Selección guardada de tablas, rutinas, formato (Markdown/JSON/Mermaid) y opciones de anonimización que puedes regenerar en un clic cada vez que el esquema cambie.',
  'helpCenter.gloss.principal.term': 'Principal (Login / Usuario / Rol)',
  'helpCenter.gloss.principal.def':
    'Identidad de seguridad en SQL Server o PostgreSQL (login de servidor, usuario de base o rol) cuyos permisos directos y heredados se auditan en el Explorador.',
  'helpCenter.gloss.rojo.term': 'ROJO (Bloqueo estricto)',
  'helpCenter.gloss.rojo.def':
    'Estado de auditoría asignado a cuentas con privilegios máximos (sysadmin, superuser, db_owner global). TejonMap bloquea el escaneo sin excepción para proteger producción.',
  'helpCenter.gloss.sha256.term': 'Cadena SHA-256 (Auditoría e Instalador)',
  'helpCenter.gloss.sha256.def':
    'Huella criptográfica usada tanto para detectar alteraciones en el registro local de auditoría como para verificar la integridad del instalador antes de actualizar.',
  'helpCenter.gloss.tejonmapRo.term': 'tejonmap_ro',
  'helpCenter.gloss.tejonmapRo.def':
    'Nombre convencional de la cuenta recomendada de solo lectura con privilegios mínimos de metadatos (VIEW ANY DEFINITION / pg_read_all_stats) generada por TejonMap.',
  'helpCenter.gloss.vault.term': 'Bóveda Local (Frase Maestra)',
  'helpCenter.gloss.vault.def':
    'Protección criptográfica opcional del catálogo SQLite local. Al bloquear la bóveda, nadie puede abrir servidores ni notas sin ingresar la Frase Maestra.',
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
  'helpCenter.shortcuts.s3Desc': 'Ejecuta la consulta SQL activa en el editor de Consultas SQL.',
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
    'Verifica si tu organización aplica una Política TI que deshabilita la comprobación de actualizaciones, o si un proxy/firewall bloquea api.github.com. Siempre puedes descargar el instalador oficial manualmente desde GitHub Releases.',
} as const
