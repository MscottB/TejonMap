-- Live PostgreSQL Docker integration test seed for internal/scanner/postgres/integration_test.go
-- Requires superuser connection on database `postgres`.

CREATE ROLE tejon_ro WITH LOGIN PASSWORD 'TejonRoPass123!';
GRANT pg_monitor TO tejon_ro;

CREATE DATABASE tejon_demo;
GRANT CONNECT ON DATABASE tejon_demo TO tejon_ro;

\connect tejon_demo

CREATE TYPE order_status AS ENUM ('pending', 'review', 'approved', 'cancelled');

CREATE TABLE public.customers (
    id SERIAL PRIMARY KEY,
    email VARCHAR(120) NOT NULL
);

COMMENT ON TABLE public.customers IS 'Clientes maestros de prueba';

CREATE TABLE public.orders (
    id SERIAL PRIMARY KEY,
    customer_id INT NOT NULL REFERENCES public.customers(id),
    total NUMERIC(12,2) NOT NULL CHECK (total >= 0),
    status order_status NOT NULL DEFAULT 'pending'
);

CREATE OR REPLACE FUNCTION public.review_order(p_order_id INT)
RETURNS VOID
LANGUAGE plpgsql
AS $$
BEGIN
    IF p_order_id > 0 THEN
        UPDATE public.orders
        SET status = 'review'
        WHERE id = p_order_id;
    END IF;
END;
$$;
