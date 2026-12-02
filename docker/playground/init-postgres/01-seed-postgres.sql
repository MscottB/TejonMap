-- TejonMap PostgreSQL Playground Seed
-- Realistic multi-database environment: analytics_dwh, crm_portal, hr_payroll
-- Accounts:
--   1. lab_admin            (Full Superuser / AMBER)
--   2. tejonmap_ro_all      (Read-Only all DBs / GREEN)
--   3. tejonmap_ro_analytics(Read-Only analytics_dwh & crm_portal only, blocked on hr_payroll)
--   4. tejonmap_limited     (Restricted partial access on crm_portal only / RED)

-- ============================================================================
-- 1. Roles & Logins
-- ============================================================================

CREATE ROLE tejonmap_ro_all WITH LOGIN INHERIT PASSWORD 'TejonLab_RoAll!2026';
ALTER ROLE tejonmap_ro_all SET default_transaction_read_only = on;
GRANT pg_monitor TO tejonmap_ro_all;
GRANT pg_read_all_stats TO tejonmap_ro_all;

CREATE ROLE tejonmap_ro_analytics WITH LOGIN INHERIT PASSWORD 'TejonLab_RoAna!2026';
ALTER ROLE tejonmap_ro_analytics SET default_transaction_read_only = on;
GRANT pg_monitor TO tejonmap_ro_analytics;
GRANT pg_read_all_stats TO tejonmap_ro_analytics;

CREATE ROLE tejonmap_limited WITH LOGIN INHERIT PASSWORD 'TejonLab_Limited!2026';
ALTER ROLE tejonmap_limited SET default_transaction_read_only = on;

-- Realistic application & business RBAC roles (nologin + service account)
CREATE ROLE role_bi_analyst NOLOGIN;
CREATE ROLE role_crm_support NOLOGIN;
CREATE ROLE role_hr_manager NOLOGIN;
CREATE ROLE app_analytics_svc WITH LOGIN PASSWORD 'TejonLab_Svc!2026';
GRANT role_bi_analyst TO app_analytics_svc;

-- ============================================================================
-- 2. Databases
-- ============================================================================

CREATE DATABASE analytics_dwh OWNER lab_admin;
CREATE DATABASE crm_portal OWNER lab_admin;
CREATE DATABASE hr_payroll OWNER lab_admin;

-- Secure database-level access boundaries (revoke PUBLIC CONNECT on app DBs)
REVOKE CREATE ON DATABASE postgres FROM PUBLIC;
REVOKE ALL ON DATABASE analytics_dwh FROM PUBLIC;
REVOKE ALL ON DATABASE crm_portal FROM PUBLIC;
REVOKE ALL ON DATABASE hr_payroll FROM PUBLIC;

-- tejonmap_ro_all can inspect every DB
GRANT CONNECT ON DATABASE postgres, analytics_dwh, crm_portal, hr_payroll TO tejonmap_ro_all;

-- tejonmap_ro_analytics can inspect ONLY analytics_dwh & crm_portal (never hr_payroll)
GRANT CONNECT ON DATABASE analytics_dwh, crm_portal TO tejonmap_ro_analytics;

-- tejonmap_limited has access ONLY to crm_portal
GRANT CONNECT ON DATABASE crm_portal TO tejonmap_limited;

-- app_analytics_svc connects to analytics_dwh
GRANT CONNECT ON DATABASE analytics_dwh TO app_analytics_svc;

-- ============================================================================
-- 3. Populate analytics_dwh
-- ============================================================================
\connect analytics_dwh

REVOKE CREATE ON SCHEMA public FROM PUBLIC;

CREATE SCHEMA core;
CREATE SCHEMA analytics;

CREATE EXTENSION IF NOT EXISTS postgres_fdw;

CREATE SERVER erp_core_fdw
    FOREIGN DATA WRAPPER postgres_fdw
    OPTIONS (host 'mssql-or-erp.internal.local', port '5432', dbname 'CoreERP_Bridge');

CREATE TYPE core.order_channel AS ENUM ('WEB', 'MOBILE', 'B2B', 'MARKETPLACE');
CREATE TYPE core.customer_tier AS ENUM ('STANDARD', 'SILVER', 'GOLD', 'ENTERPRISE');

CREATE TABLE core.dim_customers (
    customer_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    external_code VARCHAR(32) NOT NULL UNIQUE,
    legal_name VARCHAR(180) NOT NULL,
    tier core.customer_tier NOT NULL DEFAULT 'STANDARD',
    country_code CHAR(2) NOT NULL DEFAULT 'CL',
    credit_limit NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (credit_limit >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE core.dim_customers IS 'Dimension maestra de clientes sincronizada desde CoreERP.';
COMMENT ON COLUMN core.dim_customers.tier IS 'Segmento comercial utilizado para tasas y limites de credito.';

CREATE TABLE core.dim_products (
    product_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku VARCHAR(40) NOT NULL UNIQUE,
    product_name VARCHAR(160) NOT NULL,
    category VARCHAR(60) NOT NULL,
    unit_price NUMERIC(12,2) NOT NULL CHECK (unit_price >= 0),
    tax_exempt BOOLEAN NOT NULL DEFAULT FALSE
);

COMMENT ON TABLE core.dim_products IS 'Catalogo analitico de productos y precios base.';

CREATE TABLE analytics.fact_orders (
    order_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES core.dim_customers(customer_id),
    product_id BIGINT NOT NULL REFERENCES core.dim_products(product_id),
    channel core.order_channel NOT NULL DEFAULT 'WEB',
    gross_amount NUMERIC(14,2) NOT NULL CHECK (gross_amount >= 0),
    discount_amount NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
    commission_rate NUMERIC(5,4) NOT NULL DEFAULT 0.0000,
    settlement_status VARCHAR(24) NOT NULL DEFAULT 'PENDING'
        CHECK (settlement_status IN ('PENDING', 'READY', 'SETTLED', 'ON_HOLD', 'DISPUTED')),
    order_date DATE NOT NULL DEFAULT CURRENT_DATE
);

COMMENT ON TABLE analytics.fact_orders IS 'Tabla de hechos de ordenes; columnas commission_rate y settlement_status dependen de reglas condicionales.';
COMMENT ON COLUMN analytics.fact_orders.commission_rate IS 'Derivado condicionalmente segun channel y customer tier.';
COMMENT ON COLUMN analytics.fact_orders.settlement_status IS 'Actualizado por trg_fact_orders_status y fn_recalculate_commission.';

-- Partitioned event stream table (collapsed nicely by TejonMap Level 3 ER)
CREATE TABLE analytics.events (
    event_id BIGINT GENERATED ALWAYS AS IDENTITY,
    event_ts TIMESTAMPTZ NOT NULL,
    customer_id BIGINT,
    event_type VARCHAR(40) NOT NULL,
    payload_size INT NOT NULL DEFAULT 0,
    PRIMARY KEY (event_id, event_ts)
) PARTITION BY RANGE (event_ts);

CREATE TABLE analytics.events_2026_01 PARTITION OF analytics.events
    FOR VALUES FROM ('2026-01-01 00:00:00Z') TO ('2026-02-01 00:00:00Z');
CREATE TABLE analytics.events_2026_02 PARTITION OF analytics.events
    FOR VALUES FROM ('2026-02-01 00:00:00Z') TO ('2026-03-01 00:00:00Z');
CREATE TABLE analytics.events_2026_03 PARTITION OF analytics.events
    FOR VALUES FROM ('2026-03-01 00:00:00Z') TO ('2026-04-01 00:00:00Z');

CREATE FOREIGN TABLE analytics.ext_crm_accounts (
    account_id BIGINT,
    account_name VARCHAR(160),
    health_score INT
) SERVER erp_core_fdw OPTIONS (schema_name 'dbo', table_name 'Customers');

CREATE VIEW analytics.v_channel_revenue AS
SELECT
    f.channel,
    f.settlement_status,
    COUNT(*) AS orders_count,
    SUM(f.gross_amount - f.discount_amount) AS net_revenue
FROM analytics.fact_orders f
GROUP BY f.channel, f.settlement_status;

CREATE OR REPLACE FUNCTION analytics.fn_recalculate_commission(p_order_id BIGINT)
RETURNS NUMERIC
LANGUAGE plpgsql
AS $$
DECLARE
    v_channel core.order_channel;
    v_tier core.customer_tier;
    v_gross NUMERIC(14,2);
    v_rate NUMERIC(5,4);
BEGIN
    SELECT o.channel, c.tier, o.gross_amount
      INTO v_channel, v_tier, v_gross
      FROM analytics.fact_orders o
      JOIN core.dim_customers c ON c.customer_id = o.customer_id
     WHERE o.order_id = p_order_id;

    IF v_channel = 'MARKETPLACE' THEN
        v_rate := 0.1250;
    ELSIF v_channel = 'B2B' AND v_tier = 'ENTERPRISE' THEN
        v_rate := 0.0350;
    ELSIF v_gross > 10000 THEN
        v_rate := 0.0500;
    ELSE
        v_rate := 0.0750;
    END IF;

    UPDATE analytics.fact_orders
       SET commission_rate = v_rate,
           settlement_status = CASE
               WHEN v_gross >= 50000 THEN 'ON_HOLD'
               ELSE 'READY'
           END
     WHERE order_id = p_order_id;

    RETURN v_rate;
END;
$$;

CREATE OR REPLACE FUNCTION analytics.fn_trg_fact_orders_status()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.discount_amount > NEW.gross_amount * 0.40 THEN
        NEW.settlement_status := 'ON_HOLD';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_fact_orders_status
    BEFORE INSERT OR UPDATE ON analytics.fact_orders
    FOR EACH ROW
    EXECUTE FUNCTION analytics.fn_trg_fact_orders_status();

INSERT INTO core.dim_customers (external_code, legal_name, tier, country_code, credit_limit) VALUES
    ('CUST-1001', 'Andes Logistics S.A.', 'ENTERPRISE', 'CL', 120000.00),
    ('CUST-1002', 'Cordillera Retail Ltda.', 'GOLD', 'CL', 45000.00),
    ('CUST-1003', 'Pacifico Cloud Corp.', 'SILVER', 'PE', 15000.00);

INSERT INTO core.dim_products (sku, product_name, category, unit_price) VALUES
    ('SKU-ERP-01', 'Licencia Modulo Contable', 'Software', 1490.00),
    ('SKU-ERP-02', 'Conector BI Mensual', 'Addons', 390.00),
    ('SKU-SRV-09', 'Soporte Dedicado 24x7', 'Services', 2200.00);

INSERT INTO analytics.fact_orders (customer_id, product_id, channel, gross_amount, discount_amount, commission_rate, settlement_status) VALUES
    (1, 1, 'B2B', 14900.00, 500.00, 0.0350, 'SETTLED'),
    (2, 2, 'MARKETPLACE', 3900.00, 150.00, 0.1250, 'READY'),
    (3, 3, 'WEB', 2200.00, 0.00, 0.0750, 'PENDING');

INSERT INTO analytics.events (event_ts, customer_id, event_type, payload_size) VALUES
    ('2026-01-15T10:00:00Z', 1, 'ORDER_SYNCED', 512),
    ('2026-02-10T14:20:00Z', 2, 'COMMISSION_CALC', 384),
    ('2026-03-04T09:15:00Z', 3, 'WEBHOOK_OK', 256);

-- Schema & object grants in analytics_dwh
GRANT USAGE ON SCHEMA public, core, analytics TO tejonmap_ro_all, tejonmap_ro_analytics, role_bi_analyst;
GRANT SELECT ON ALL TABLES IN SCHEMA core, analytics TO role_bi_analyst;
GRANT INSERT, UPDATE ON analytics.fact_orders TO app_analytics_svc;

-- ============================================================================
-- 4. Populate crm_portal
-- ============================================================================
\connect crm_portal

REVOKE CREATE ON SCHEMA public FROM PUBLIC;

CREATE TABLE public.accounts (
    account_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_code VARCHAR(32) NOT NULL UNIQUE,
    company_name VARCHAR(160) NOT NULL,
    support_plan VARCHAR(24) NOT NULL CHECK (support_plan IN ('BASIC', 'PRO', 'ENTERPRISE')),
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE public.support_tickets (
    ticket_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES public.accounts(account_id),
    priority SMALLINT NOT NULL CHECK (priority BETWEEN 1 AND 4),
    status VARCHAR(24) NOT NULL DEFAULT 'OPEN'
        CHECK (status IN ('OPEN', 'IN_PROGRESS', 'ESCALATED', 'RESOLVED', 'CLOSED')),
    sla_breached BOOLEAN NOT NULL DEFAULT FALSE,
    assigned_team VARCHAR(40) NOT NULL DEFAULT 'L1_SUPPORT',
    opened_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE public.support_tickets IS 'Tickets de soporte con escalamiento automatico segun prioridad y SLA.';
COMMENT ON COLUMN public.support_tickets.sla_breached IS 'Calculado por fn_escalate_ticket cuando priority = 1 o supera 24h.';

CREATE VIEW public.v_open_tickets AS
SELECT
    t.ticket_id,
    a.company_name,
    t.priority,
    t.status,
    t.sla_breached,
    t.assigned_team
FROM public.support_tickets t
JOIN public.accounts a ON a.account_id = t.account_id
WHERE t.status <> 'CLOSED';

CREATE OR REPLACE FUNCTION public.fn_escalate_ticket(p_ticket_id BIGINT)
RETURNS TEXT
LANGUAGE plpgsql
AS $$
DECLARE
    v_priority SMALLINT;
BEGIN
    SELECT priority INTO v_priority
      FROM public.support_tickets
     WHERE ticket_id = p_ticket_id;

    IF v_priority = 1 THEN
        UPDATE public.support_tickets
           SET status = 'ESCALATED',
               sla_breached = TRUE,
               assigned_team = 'L3_CORE_ENG'
         WHERE ticket_id = p_ticket_id;
        RETURN 'ESCALATED_L3';
    ELSE
        UPDATE public.support_tickets
           SET status = 'IN_PROGRESS',
               assigned_team = 'L2_APP'
         WHERE ticket_id = p_ticket_id;
        RETURN 'ASSIGNED_L2';
    END IF;
END;
$$;

INSERT INTO public.accounts (customer_code, company_name, support_plan) VALUES
    ('CUST-1001', 'Andes Logistics S.A.', 'ENTERPRISE'),
    ('CUST-1002', 'Cordillera Retail Ltda.', 'PRO');

INSERT INTO public.support_tickets (account_id, priority, status, sla_breached, assigned_team) VALUES
    (1, 1, 'ESCALATED', TRUE, 'L3_CORE_ENG'),
    (2, 3, 'OPEN', FALSE, 'L1_SUPPORT');

GRANT USAGE ON SCHEMA public TO tejonmap_ro_all, tejonmap_ro_analytics, tejonmap_limited, role_crm_support;
GRANT SELECT, UPDATE ON public.support_tickets TO role_crm_support;
GRANT SELECT ON public.accounts TO role_crm_support;

-- ============================================================================
-- 5. Populate hr_payroll (restricted DB for testing scoped RO accounts)
-- ============================================================================
\connect hr_payroll

REVOKE CREATE ON SCHEMA public FROM PUBLIC;

CREATE TABLE public.employees (
    employee_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    badge_number VARCHAR(20) NOT NULL UNIQUE,
    department VARCHAR(60) NOT NULL,
    contract_type VARCHAR(24) NOT NULL CHECK (contract_type IN ('FULL_TIME', 'CONTRACTOR')),
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE public.payroll_runs (
    run_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    period_yyyymm CHAR(6) NOT NULL,
    employee_id BIGINT NOT NULL REFERENCES public.employees(employee_id),
    gross_pay NUMERIC(12,2) NOT NULL CHECK (gross_pay >= 0),
    bonus_eligible BOOLEAN NOT NULL DEFAULT FALSE,
    run_status VARCHAR(20) NOT NULL DEFAULT 'DRAFT' CHECK (run_status IN ('DRAFT', 'APPROVED', 'PAID'))
);

CREATE OR REPLACE FUNCTION public.fn_close_payroll_period(p_period CHAR(6))
RETURNS INT
LANGUAGE plpgsql
AS $$
DECLARE
    v_updated INT;
BEGIN
    UPDATE public.payroll_runs
       SET run_status = 'APPROVED'
     WHERE period_yyyymm = p_period
       AND run_status = 'DRAFT';
    GET DIAGNOSTICS v_updated = ROW_COUNT;
    RETURN v_updated;
END;
$$;

INSERT INTO public.employees (badge_number, department, contract_type) VALUES
    ('EMP-001', 'Engineering', 'FULL_TIME'),
    ('EMP-002', 'Finance', 'FULL_TIME');

INSERT INTO public.payroll_runs (period_yyyymm, employee_id, gross_pay, bonus_eligible, run_status) VALUES
    ('202611', 1, 4500.00, TRUE, 'PAID'),
    ('202611', 2, 3800.00, FALSE, 'APPROVED');

-- Only tejonmap_ro_all and role_hr_manager get USAGE in hr_payroll;
-- tejonmap_ro_analytics & tejonmap_limited are excluded.
GRANT USAGE ON SCHEMA public TO tejonmap_ro_all, role_hr_manager;
GRANT SELECT, INSERT, UPDATE ON public.employees, public.payroll_runs TO role_hr_manager;
