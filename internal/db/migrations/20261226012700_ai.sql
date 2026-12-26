-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- What a space has to do with the model of the operator. No row means off. The tokens are the ones
-- of the day used_on only. leased_until is set while a request of the space is under way.
CREATE TABLE ai_spaces (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL UNIQUE REFERENCES spaces (id) ON DELETE CASCADE,
    enabled      boolean NOT NULL,
    used_on      date,
    used_tokens  bigint NOT NULL DEFAULT 0 CHECK (used_tokens >= 0),
    leased_until timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE ai_spaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_spaces FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON ai_spaces
    USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));

-- A suggestion never is the category. A source without a category means that the model was asked and
-- nothing is left to suggest: it named no category of the list, or a person dismissed it.
ALTER TABLE transactions
    ADD COLUMN suggested_category_id uuid,
    ADD COLUMN suggestion_source     text CHECK (suggestion_source IN ('ai')),
    ADD CONSTRAINT transactions_suggestion_check CHECK (suggested_category_id IS NULL OR suggestion_source IS NOT NULL),
    ADD CONSTRAINT transactions_suggestion_fkey FOREIGN KEY (space_id, suggested_category_id) REFERENCES categories (space_id, id)
        ON DELETE SET NULL (suggested_category_id) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX transactions_suggestion_idx ON transactions (space_id, suggested_category_id);
CREATE INDEX transactions_unasked_idx ON transactions (space_id, booking_date DESC, id DESC)
    WHERE category_source IS NULL AND suggestion_source IS NULL;

-- The job knows no person. It learns only which spaces are switched on and who is in them, and does
-- the rest under row-level security.
CREATE FUNCTION cashflut_ai_members() RETURNS TABLE (space_id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT a.space_id, m.user_id FROM public.ai_spaces a
    JOIN public.space_members m ON m.space_id = a.space_id
    WHERE a.enabled
    ORDER BY a.space_id, m.created_at, m.id
$$;

-- The budget is one for the installation, so the sum covers spaces the caller does not see. It
-- returns only the sum.
CREATE FUNCTION cashflut_ai_tokens_used(p_day date) RETURNS bigint
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ SELECT COALESCE(sum(a.used_tokens), 0)::bigint FROM public.ai_spaces a WHERE a.used_on = p_day $$;

-- Adds the tokens to an own space that is switched on, when the budget of the day has room for them.
-- The lock lets one caller at a time compare and add.
-- +goose StatementBegin
CREATE FUNCTION cashflut_reserve_ai_tokens(p_space_id uuid, p_day date, p_tokens bigint, p_budget bigint) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_tokens <= 0 OR NOT EXISTS (SELECT FROM public.cashflut_current_spaces() AS s (id) WHERE s.id = p_space_id) THEN
        RETURN false;
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('cashflut_ai_tokens', 0));
    IF public.cashflut_ai_tokens_used(p_day) + p_tokens > p_budget THEN
        RETURN false;
    END IF;
    UPDATE public.ai_spaces a
    SET used_tokens = CASE WHEN a.used_on = p_day THEN a.used_tokens ELSE 0 END + p_tokens,
        used_on = p_day, updated_at = now()
    WHERE a.space_id = p_space_id AND a.enabled;
    RETURN FOUND;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION cashflut_ai_members(), cashflut_ai_tokens_used(date),
    cashflut_reserve_ai_tokens(uuid, date, bigint, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_ai_members(), cashflut_ai_tokens_used(date),
    cashflut_reserve_ai_tokens(uuid, date, bigint, bigint) TO cashflut_app;

-- +goose Down

DROP FUNCTION cashflut_reserve_ai_tokens(uuid, date, bigint, bigint);
DROP FUNCTION cashflut_ai_tokens_used(date);
DROP FUNCTION cashflut_ai_members();
ALTER TABLE transactions DROP COLUMN suggestion_source, DROP COLUMN suggested_category_id;
DROP TABLE ai_spaces;
