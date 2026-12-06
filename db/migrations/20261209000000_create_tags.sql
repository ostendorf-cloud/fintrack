-- migrate:up

CREATE TABLE tags (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    name       text NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name)
);

-- Deleting a tag or a transaction removes the link, never the other side.
CREATE TABLE transaction_tags (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    transaction_id uuid NOT NULL,
    tag_id         uuid NOT NULL,
    PRIMARY KEY (tenant_id, transaction_id, tag_id),
    FOREIGN KEY (tenant_id, transaction_id) REFERENCES transactions (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, tag_id) REFERENCES tags (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX transaction_tags_tag_idx ON transaction_tags (tenant_id, tag_id);

-- Project totals and the tax list read these columns.
CREATE INDEX transactions_project_idx ON transactions (tenant_id, project_id) WHERE project_id IS NOT NULL;
CREATE INDEX transactions_tax_year_idx ON transactions (tenant_id, tax_year) WHERE tax_year IS NOT NULL;

ALTER TABLE tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tags
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE transaction_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE transaction_tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON transaction_tags
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- migrate:down

DROP INDEX transactions_tax_year_idx;
DROP INDEX transactions_project_idx;
DROP TABLE transaction_tags;
DROP TABLE tags;
