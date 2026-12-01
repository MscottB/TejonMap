# TejonMap

**TejonMap** es una aplicación de escritorio nativa para **Windows 10/11** (construida con **Wails v2 + Go + Vue 3 + SQLite puro en Go**) diseñada para descubrir e inventariar de forma **estrictamente de solo lectura** entornos mixtos de **SQL Server** y **PostgreSQL**, visualizar su topología, dependencias cruzadas y permisos en diagramas interactivos, y exportar contexto seguro para asistencia con IA.

## ¿Por qué TejonMap?

Al igual que el tejón excava y construye extensas redes de túneles subterráneos con total precisión, TejonMap se sumerge en las profundidades de tus bases de datos para descubrir, conectar y trazar un mapa visual claro de toda tu arquitectura de información.

## Características principales (v1)

- **Descubrimiento estrictamente en solo lectura:** Sin superficie para ejecutar SQL arbitrario; únicamente plantillas `SELECT` fijas y auditables sobre vistas de catálogo del sistema.
- **Auditoría Previa (*Pre-Flight Audit*):** Verifica roles y permisos efectivos antes de escanear y genera scripts SQL mínimos de solo lectura cuando detecta privilegios elevados o permisos insuficientes.
- **Protección de carga y sesión:** Límites estrictos de concurrencia (`SetMaxOpenConns(2)`), `READ UNCOMMITTED` / `READ ONLY`, `LOCK_TIMEOUT` / `statement_timeout`, cancelación inmediata y compatibilidad adaptativa desde **SQL Server 2008 R2+** y **PostgreSQL 9.5+**.
- **Caché local offline cifrada en reposo:** Persistencia en `%APPDATA%\TejonMap\tejonmap.db` (SQLite puro Go con `modernc.org/sqlite` en modo WAL) con cifrado **AES-256-GCM**, sello mediante **Windows DPAPI**, **Windows Credential Manager** y bloqueo opcional por contraseña maestra/PIN (Argon2id).
- **Cero telemetría:** Sin salidas automáticas a internet ni envío de datos de negocio.
- **Mapa interactivo y Constructor de Contexto IA:** Visualización en 3 niveles con `@vue-flow/core`, anotaciones de negocio persistentes, intercambio entre desarrolladores (`.tejonbundle.json`) y exportación compacta con anonimización opcional.

## Licencia

Este proyecto se distribuye bajo la licencia **FSL-1.1-MIT** (*Functional Source License, Version 1.1, MIT Future License*). Consulta el archivo [LICENSE](LICENSE) para ver los términos completos.

## Exención de Responsabilidad y Uso Bajo Propio Riesgo (*AS-IS*)

**TEJONMAP SE ENTREGA "TAL CUAL" (*AS-IS*), SIN GARANTÍAS DE NINGÚN TIPO, EXPRESAS O IMPLÍCITAS.**

El usuario es el único responsable de:

1. Contar con autorización explícita y cumplir las políticas internas de seguridad, cambio y acceso antes de conectar TejonMap a cualquier servidor o base de datos.
2. Operar preferentemente con credenciales dedicadas de **solo lectura** validadas mediante la Auditoría Previa.
3. Revisar cualquier salida exportada (incluidos resúmenes de contexto para IA o paquetes `.tejonbundle.json`) conforme a las políticas de confidencialidad de su organización.

En ningún caso los autores o colaboradores serán responsables por daños directos, indirectos, incidentales, especiales o consecuentes derivados del uso o imposibilidad de uso de este software.
