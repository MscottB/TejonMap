# TejonMap Docker Compose Playground

> ⚠️ **Solo laboratorio local:** este entorno contiene contraseñas de prueba conocidas, usuarios administrativos (`sa` / `lab_admin`) y puertos locales en `127.0.0.1` pensados exclusivamente para desarrollo y pruebas de TejonMap. Nunca uses estas credenciales ni esta configuración en entornos compartidos o de producción.

Entorno local realista y con recursos acotados para probar TejonMap contra **SQL Server 2022 Express** y **PostgreSQL 16 Alpine** con múltiples bases de datos, esquemas, triggers, procedimientos almacenados, columnas condicionales, tablas particionadas, linked servers/FDW y credenciales diferenciadas.

## Recursos y puertos asignados

| Servicio | Contenedor | Puerto Host (`localhost`) | Límite RAM | Límite CPU |
|---|---|---|---|---|
| PostgreSQL 16 Alpine | `tejonmap-lab-pg` | `15432` | `256m` (`shared_buffers=32MB`) | `0.5` |
| SQL Server 2022 Express | `tejonmap-lab-mssql` | `14333` | `2g` (`MSSQL_MEMORY_LIMIT_MB=1024`) | `1.0` |

## Comandos rápidos

```powershell
# Levantar ambos motores e inicializar todas las bases de datos de prueba
docker compose -f docker/playground/docker-compose.yml up -d

# Detener temporalmente sin perder datos ni configuración
docker compose -f docker/playground/docker-compose.yml stop

# Volver a levantar ambos motores
docker compose -f docker/playground/docker-compose.yml start

# Levantar solo uno a la vez (si deseas ahorrar más RAM)
docker compose -f docker/playground/docker-compose.yml up -d postgres
docker compose -f docker/playground/docker-compose.yml up -d mssql mssql-init

# Eliminar contenedores (conservando volúmenes)
docker compose -f docker/playground/docker-compose.yml down

# Reinicio limpio desde cero (borra volúmenes y vuelve a ejecutar seeds)
docker compose -f docker/playground/docker-compose.yml down -v
docker compose -f docker/playground/docker-compose.yml up -d
```

## Credenciales listas para TejonMap

> Nota TLS para laboratorio local: en TejonMap utiliza `Modo TLS: disable` (o `true` con `Confiar en certificado del servidor` habilitado para SQL Server).

### SQL Server (`localhost`, puerto `14333`)

Bases creadas: `CoreERP`, `BillingDB`, `ReportingDWH`.

| Tipo de cuenta | Usuario | Contraseña | Base inicial recomendada | Semáforo esperado | Alcance |
|---|---|---|---|---|---|
| **Full (sysadmin)** | `sa` o `erp_admin` | `TejonLab_Admin!2026` | `master` | `ÁMBAR` | Todas las bases (requiere override explícito en TejonMap) |
| **Solo lectura (todas las BDs)** | `tejonmap_ro_all` | `TejonLab_RoAll!2026` | `CoreERP` | `VERDE` | Todas las BDs (`CoreERP`, `BillingDB`, `ReportingDWH`) |
| **Solo lectura (BDs específicas)** | `tejonmap_ro_erp` | `TejonLab_RoErp!2026` | `CoreERP` | `VERDE` | Solo `CoreERP` y `BillingDB` (`ReportingDWH` omitida/bloqueada) |
| **Limitada / parcial** | `tejonmap_limited` | `TejonLab_Limited!2026` | `CoreERP` | `ROJO` | Solo `CoreERP`, sin `VIEW SERVER STATE` ni `VIEW ANY DEFINITION` |

### PostgreSQL (`localhost`, puerto `15432`)

Bases creadas: `analytics_dwh`, `crm_portal`, `hr_payroll` (más `postgres`).

| Tipo de cuenta | Usuario | Contraseña | Base inicial recomendada | Semáforo esperado | Alcance |
|---|---|---|---|---|---|
| **Full (superuser)** | `lab_admin` | `TejonLab_Admin!2026` | `postgres` | `ÁMBAR` | Todas las bases (requiere override explícito en TejonMap) |
| **Solo lectura (todas las BDs)** | `tejonmap_ro_all` | `TejonLab_RoAll!2026` | `analytics_dwh` | `VERDE` | Todas las BDs (`analytics_dwh`, `crm_portal`, `hr_payroll`, `postgres`) |
| **Solo lectura (BDs específicas)** | `tejonmap_ro_analytics` | `TejonLab_RoAna!2026` | `analytics_dwh` | `VERDE` | Solo `analytics_dwh` y `crm_portal` (`hr_payroll` bloqueada por `CONNECT`) |
| **Servicio con escritura en tabla** | `app_analytics_svc` | `TejonLab_Svc!2026` | `analytics_dwh` | `ÁMBAR` | Solo `analytics_dwh` (`INSERT, UPDATE` sobre `analytics.fact_orders` + `role_bi_analyst`) |
| **Limitada / parcial** | `tejonmap_limited` | `TejonLab_Limited!2026` | `crm_portal` | `ROJO` | Solo `crm_portal`, sin `pg_monitor` |
