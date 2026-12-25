-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The categories of a space, in two levels. A category with a key is one of the starting set: the
-- app translates it until somebody gives it a name. Unsorted is no row: a transaction without a
-- category is unsorted.
CREATE TABLE categories (
    id             uuid PRIMARY KEY,
    space_id       uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    parent_id      uuid,
    key            text CHECK (key ~ '^[a-z_]+(\.[a-z_]+)?$'),
    name           text CHECK (name ~ '\S' AND char_length(name) <= 100),
    kind           text NOT NULL CHECK (kind IN ('income', 'spending', 'saving', 'transfer', 'contribution')),
    position       integer NOT NULL DEFAULT 1000,
    -- Both columns only serve the foreign key below: the parent is a main category of the same kind.
    is_main        boolean NOT NULL GENERATED ALWAYS AS (parent_id IS NULL) STORED,
    parent_is_main boolean GENERATED ALWAYS AS (CASE WHEN parent_id IS NOT NULL THEN true END) STORED,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (key IS NOT NULL OR name IS NOT NULL),
    UNIQUE (space_id, key),
    UNIQUE (space_id, id),
    UNIQUE (space_id, id, kind, is_main),
    FOREIGN KEY (space_id, parent_id, kind, parent_is_main) REFERENCES categories (space_id, id, kind, is_main)
);
CREATE INDEX categories_parent_idx ON categories (space_id, parent_id, kind, parent_is_main);

-- Every condition that is set must hold. The lowest priority wins, then the newest rule.
CREATE TABLE category_rules (
    id                     uuid PRIMARY KEY,
    space_id               uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    category_id            uuid NOT NULL,
    priority               integer NOT NULL CHECK (priority BETWEEN 1 AND 1000),
    counterparty           text CHECK (counterparty ~ '\S'),
    counterparty_iban      text CHECK (counterparty_iban ~ '^[A-Z0-9]+$'),
    purpose                text CHECK (purpose ~ '\S'),
    amount_min             numeric(19, 4) CHECK (amount_min >= 0),
    amount_max             numeric(19, 4) CHECK (amount_max >= 0),
    merchant_category_code text CHECK (merchant_category_code ~ '^[0-9]{4}$'),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(counterparty, counterparty_iban, purpose, amount_min, amount_max, merchant_category_code) > 0),
    CHECK (amount_min <= amount_max),
    FOREIGN KEY (space_id, category_id) REFERENCES categories (space_id, id)
);
CREATE INDEX category_rules_category_idx ON category_rules (space_id, category_id);

-- The key is checked at the commit, because an account that changes its space takes its transactions along
-- before they get a category of the new space.
ALTER TABLE transactions
    ADD COLUMN category_id uuid,
    ADD COLUMN category_source text CHECK (category_source IN ('manual', 'rule', 'transfer')),
    -- Only a person can choose Unsorted, which is a source without a category.
    ADD CONSTRAINT transactions_category_check
        CHECK (category_source IS NOT DISTINCT FROM 'manual' OR (category_id IS NULL) = (category_source IS NULL)),
    ADD CONSTRAINT transactions_category_fkey FOREIGN KEY (space_id, category_id) REFERENCES categories (space_id, id)
        DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX transactions_category_idx ON transactions (space_id, category_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['categories', 'category_rules'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

CREATE FUNCTION cashflut_iban(p_text text) RETURNS text
LANGUAGE sql IMMUTABLE
AS $$ SELECT upper(replace(p_text, ' ', '')) $$;

-- The starting set of a space. Only the owner of the schema may call it.
CREATE FUNCTION cashflut_add_default_categories(p_space_id uuid, p_kind text) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH defaults (position, key, kind) AS (VALUES
        (10, 'income', 'income'), (11, 'income.salary', 'income'), (12, 'income.refunds', 'income'),
        (13, 'income.interest', 'income'), (14, 'income.other', 'income'),
        (20, 'housing', 'spending'), (21, 'housing.rent', 'spending'), (22, 'housing.energy', 'spending'),
        (23, 'housing.internet', 'spending'), (24, 'housing.furnishing', 'spending'),
        (30, 'living', 'spending'), (31, 'living.groceries', 'spending'), (32, 'living.drugstore', 'spending'),
        (33, 'living.eating_out', 'spending'),
        (40, 'mobility', 'spending'), (41, 'mobility.car', 'spending'), (42, 'mobility.fuel', 'spending'),
        (43, 'mobility.public_transport', 'spending'),
        (50, 'insurance', 'spending'), (60, 'health', 'spending'),
        (70, 'leisure', 'spending'), (71, 'leisure.subscriptions', 'spending'), (72, 'leisure.sport', 'spending'),
        (73, 'leisure.travel', 'spending'), (74, 'leisure.hobbies', 'spending'),
        (80, 'shopping', 'spending'), (81, 'shopping.clothing', 'spending'), (82, 'shopping.electronics', 'spending'),
        (90, 'gifts', 'spending'), (100, 'taxes', 'spending'), (110, 'savings', 'saving'),
        (120, 'transfers', 'transfer'), (130, 'contributions', 'contribution')
    ), ids AS MATERIALIZED (
        SELECT d.*, uuidv7() AS id FROM defaults d WHERE d.key <> 'contributions' OR p_kind = 'household'
    )
    INSERT INTO public.categories (id, space_id, parent_id, key, kind, position)
    SELECT i.id, p_space_id, m.id, i.key, i.kind, i.position
    FROM ids i LEFT JOIN ids m ON m.key = split_part(i.key, '.', 1) AND i.key LIKE '%.%'
$$;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_create_space(p_space_id uuid, p_member_id uuid, p_kind text, p_name text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    IF public.cashflut_current_user() IS NULL THEN
        RAISE EXCEPTION 'no current user';
    END IF;
    INSERT INTO public.spaces (id, kind, name) VALUES (p_space_id, p_kind, p_name);
    INSERT INTO public.space_members (id, space_id, kind, user_id)
    VALUES (p_member_id, p_space_id, p_kind, public.cashflut_current_user());
    PERFORM public.cashflut_add_default_categories(p_space_id, p_kind);
END
$$;
-- +goose StatementEnd

SELECT cashflut_add_default_categories(id, kind) FROM spaces;

-- The transactions of a household whose other side is a private account of a member. The caller sees
-- these transactions anyway, and learns nothing of the private account but that it is one.
CREATE FUNCTION cashflut_household_contributions(p_space_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT t.id FROM public.transactions t
    WHERE t.space_id = p_space_id
      AND p_space_id IN (SELECT public.cashflut_current_spaces())
      AND public.cashflut_iban(t.counterparty_iban) IN (
          SELECT public.cashflut_iban(a.iban)
          FROM public.space_members h
          JOIN public.space_members p ON p.user_id = h.user_id AND p.kind = 'personal'
          JOIN public.accounts a ON a.space_id = p.space_id
          WHERE h.space_id = p_space_id AND h.kind = 'household' AND a.iban <> '')
$$;

REVOKE ALL ON FUNCTION cashflut_iban(text), cashflut_add_default_categories(uuid, text),
    cashflut_household_contributions(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_iban(text), cashflut_household_contributions(uuid) TO cashflut_app;

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_create_space(p_space_id uuid, p_member_id uuid, p_kind text, p_name text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    IF public.cashflut_current_user() IS NULL THEN
        RAISE EXCEPTION 'no current user';
    END IF;
    INSERT INTO public.spaces (id, kind, name) VALUES (p_space_id, p_kind, p_name);
    INSERT INTO public.space_members (id, space_id, kind, user_id)
    VALUES (p_member_id, p_space_id, p_kind, public.cashflut_current_user());
END
$$;
-- +goose StatementEnd
DROP FUNCTION cashflut_household_contributions(uuid);
DROP FUNCTION cashflut_add_default_categories(uuid, text);
ALTER TABLE transactions DROP COLUMN category_source, DROP COLUMN category_id;
DROP TABLE category_rules, categories;
DROP FUNCTION cashflut_iban(text);
