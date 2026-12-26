-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

ALTER TABLE accounts DROP CONSTRAINT accounts_kind_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_kind_check
    CHECK (kind IN ('current', 'savings', 'card', 'loan', 'cash', 'depot', 'other'));

-- +goose Down

UPDATE accounts SET kind = 'other' WHERE kind = 'depot';
ALTER TABLE accounts DROP CONSTRAINT accounts_kind_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_kind_check
    CHECK (kind IN ('current', 'savings', 'card', 'loan', 'cash', 'other'));
