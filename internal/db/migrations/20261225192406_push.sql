-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The devices on which a person switched notifications on. The endpoint is an address of the push
-- service of the browser, and both keys encrypt a message for that browser.
CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    endpoint   text NOT NULL CHECK (endpoint ~ '^https://' AND char_length(endpoint) <= 2000),
    p256dh     text NOT NULL,
    auth       text NOT NULL,
    locale     text NOT NULL CHECK (locale IN ('en-US', 'de-DE')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, endpoint)
);

ALTER TABLE push_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE push_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY owner ON push_subscriptions
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

-- The end of the consent that was announced. A renewed consent has another end, so it is announced
-- again. The second column is set while a row of failed syncs is announced.
ALTER TABLE bank_connections
    ADD COLUMN consent_notified_for timestamptz,
    ADD COLUMN failure_notified_at  timestamptz;

-- The sender of the notifications knows no person. It learns only who has a device, and does the
-- rest under row-level security.
CREATE FUNCTION cashflut_people_with_devices() RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ SELECT DISTINCT s.user_id FROM public.push_subscriptions s ORDER BY s.user_id LIMIT 1000 $$;
REVOKE ALL ON FUNCTION cashflut_people_with_devices() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_people_with_devices() TO cashflut_app;

-- +goose Down

DROP FUNCTION cashflut_people_with_devices();
ALTER TABLE bank_connections DROP COLUMN consent_notified_for, DROP COLUMN failure_notified_at;
DROP TABLE push_subscriptions;
