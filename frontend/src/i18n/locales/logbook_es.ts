export const logbookEs = {
  // Reorganized sidebar sections & new Logbook tab
  'nav.sectionCatalog': 'Catálogo',
  'nav.sectionKnowledge': 'Conocimiento e IA',
  'nav.sectionSettings': 'Configuración y Seguridad',
  'nav.logbook': 'Bitácora',

  // Help modal additions
  'help.sectionLogbookTitle': '7. Bitácora y Preguntar a la IA',
  'help.sectionLogbookBody':
    'Documenta para qué sirve cada servidor, base de datos, tabla y columna, declara dependencias entre entidades o sistemas externos, y pregunta a la IA con el contexto seleccionado o recuperado por FTS5. Los bloques SQL sugeridos se abren como borrador de consulta sin ejecutarse automáticamente.',
  'help.sectionQueriesTitle': '8. Biblioteca de Consultas Solo Lectura (RO)',
  'help.sectionQueriesBody':
    'Guarda consultas SELECT / WITH / SHOW reutilizables agrupadas por tema y servidor. Requieren auditoría previa sin permisos de escritura (bloqueadas en servidores ÁMBAR o sin auditar), pasan el filtro léxico de mejor esfuerzo ReadOnlyGuard y se ejecutan en transacción READ ONLY (PostgreSQL) o con ROLLBACK forzado (SQL Server).',

  // Cross-view links
  'explorer.openInLogbookBtn': 'Abrir en bitácora',
  'servers.openInLogbookBtn': 'Bitácora',
  'servers.descriptionLabel': 'Nota:',

  // Bitácora workspace
  'logbook.title': 'Bitácora de Catálogo & Preguntas IA',
  'logbook.subtitle':
    'Describe cada servidor, base, tabla y columna para reconocerlos de un vistazo, declara dependencias manuales y consulta a la IA usando ese conocimiento.',
  'logbook.treeTitle': 'Estructura del catálogo',
  'logbook.treeSearchPlaceholder': 'Filtrar servidor, base, tabla, SP o columna...',
  'logbook.filterWithoutDesc': 'Sin descripción',
  'logbook.filterWithDeps': 'Con dependencias',
  'logbook.filterMarkerLabel': 'Marcador',
  'logbook.filterMarkerAll': 'Todos',
  'logbook.filterMarkerAny': 'Con cualquier marcador',
  'logbook.emptyTree': 'No hay servidores ni entidades que coincidan con los filtros.',
  'logbook.loadingTree': 'Cargando catálogo...',
  'logbook.loadingDbCatalog': 'Cargando tablas y SPs...',
  'logbook.emptyDbCatalog': 'Sin tablas ni rutinas catalogadas en esta base (revisa si la base fue escaneada).',
  'logbook.loadingColumns': 'Cargando columnas...',
  'logbook.emptyColumns': 'Sin columnas cargadas para este objeto.',
  'logbook.objectsSection': 'Tablas y vistas ({count})',
  'logbook.routinesSection': 'SPs, funciones y triggers ({count})',
  'logbook.selectNodePrompt': 'Selecciona un servidor, base de datos, tabla, SP o columna a la izquierda para ver o editar su bitácora.',
  'logbook.nodeKind_server': 'Servidor',
  'logbook.nodeKind_database': 'Base de datos',
  'logbook.nodeKind_object': 'Objeto',
  'logbook.nodeKind_routine': 'SP / Rutina',
  'logbook.nodeKind_column': 'Columna',
  'logbook.routineDefinitionTitle': 'Definición / Firma del SP (solo lectura)',
  'logbook.routineEncryptedNotice': 'Definición encriptada en el servidor origen (WITH ENCRYPTION).',
  'logbook.hasDescBadge': 'Con nota',
  'logbook.depsCountBadge': '{count} dep.',
  'logbook.canonicalKeyLabel': 'Clave canónica:',
  'logbook.columnMetaTitle': 'Ficha técnica de columna',
  'logbook.tableColumnsTitle': 'Columnas y tipos ({count})',
  'logbook.typeLabel': 'Tipo',
  'logbook.nullableLabel': 'Nulabilidad',
  'logbook.defaultLabel': 'Valor por defecto',
  'logbook.rulesLabel': 'Reglas / CHECK / ENUM',
  'logbook.nativeDescLabel': 'Descripción nativa',

  // Description editor & AI drafts
  'logbook.descTitle': 'Descripción / Propósito',
  'logbook.descHint':
    'Se guarda cifrada en el SQLite local y se incluye en el Contexto IA, Recuperador RAG y Paquetes de Equipo.',
  'logbook.descPlaceholder': 'Explica para qué sirve esta entidad, cómo reconocerla o qué reglas de negocio aplica...',
  'logbook.saveDescBtn': 'Guardar descripción',
  'logbook.savingDescBtn': 'Guardando...',
  'logbook.descSavedNotice': 'Descripción guardada en la bitácora.',
  'logbook.draftsTitle': 'Borradores propuestos por IA',
  'logbook.acceptDraftBtn': 'Aceptar como humano',
  'logbook.discardDraftBtn': 'Descartar',
  'logbook.draftAcceptedNotice': 'Borrador aceptado y promovido a anotación humana.',
  'logbook.draftDiscardedNotice': 'Borrador descartado.',

  // Declared dependencies
  'logbook.depsTitle': 'Depende de (dependencias declaradas)',
  'logbook.depsNotApplicable': 'Las dependencias se declaran a nivel de base de datos, objeto o columna.',
  'logbook.depsEmpty': 'No hay dependencias declaradas para esta entidad.',
  'logbook.depTargetTypeLabel': 'Tipo de destino',
  'logbook.depTargetCatalog': 'Buscar en catálogo',
  'logbook.depTargetExternal': 'Sistema externo (texto libre)',
  'logbook.depSearchPlaceholder': 'Buscar tabla, columna o base en el catálogo...',
  'logbook.depSearchBtn': 'Buscar destino',
  'logbook.depSelectTargetPlaceholder': 'Selecciona un destino del catálogo...',
  'logbook.depExternalPlaceholder': 'Ej: ERP SAP, Proceso nocturno FTP, API de facturación...',
  'logbook.depNotesPlaceholder': 'Describe por qué depende o cómo se alimenta esta relación...',
  'logbook.addDepBtn': 'Agregar dependencia',
  'logbook.addingDepBtn': 'Guardando...',
  'logbook.depSavedNotice': 'Dependencia declarada guardada.',
  'logbook.depDeletedNotice': 'Dependencia eliminada.',
  'logbook.deleteDepAria': 'Eliminar dependencia hacia {target}',
  'logbook.deleteDepTitle': 'Eliminar dependencia declarada',
  'logbook.deleteDepBody': '¿Eliminar la dependencia hacia "{target}"?',
  'logbook.deleteDepConfirmBtn': 'Eliminar dependencia',
  'logbook.detectedFksTitle': 'Claves foráneas detectadas (solo lectura)',
  'logbook.detectedFksEmpty': 'No hay claves foráneas salientes detectadas para esta tabla.',

  // Ask AI panel
  'logbook.askTitle': 'Preguntar a la IA sobre este contexto',
  'logbook.askSubtitle':
    'Usa las notas de tu bitácora, dependencias y estructura seleccionada sin guardar preguntas ni respuestas en disco.',
  'logbook.askScopeNode': 'Alcance actual: {scope}',
  'logbook.askScopeGlobal': 'Alcance actual: Todo el catálogo (búsqueda automática FTS5)',
  'logbook.askRedactHostsLabel': 'Anonimizar hosts y nombres de servidor antes de enviar a IA',
  'logbook.askPlaceholder': 'Ej: ¿Qué tablas y dependencias explican la facturación diaria y qué SELECT solo lectura usarías?',
  'logbook.askBtn': 'Preguntar a la IA',
  'logbook.askingBtn': 'Consultando...',
  'logbook.askDisabledHint': 'La conexión directa a IA (BYOK) está desactivada en Configuración IA.',
  'logbook.askOpenSettingsBtn': 'Abrir Configuración IA',
  'logbook.askAnswerTitle': 'Respuesta de la IA',
  'logbook.askOpenAsQueryBtn': 'Abrir como consulta RO',
  'logbook.askTruncatedNotice': 'El contexto fue recortado al límite máximo de tokens/bytes antes de enviarse.',
  'logbook.askUsedTitle': 'Entidades incluidas en el contexto ({count}):',
  'logbook.askPrivacyBar': 'Destino: {host} · 0 filas de datos · Hosts anonimizados: {anon}',
  'logbook.askAdHocPolicyBanner':
    'Política TI activa: la ejecución de consultas SQL ad-hoc está deshabilitada; el botón "Abrir como consulta RO" queda bloqueado.',
  'logbook.askRemotePolicyBanner':
    'Política TI activa: el proveedor IA configurado ({host}) es remoto y está bloqueado. Configura un endpoint loopback local.',
  'logbook.askRedactionPolicyBanner':
    'Política TI activa: la anonimización de hosts y nombres de servidor es obligatoria.',
} as const
