-- +goose Up
CREATE TABLE households (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    currency text NOT NULL DEFAULT 'USD' CHECK (currency = 'USD'),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE household_members (
    household_id bigint NOT NULL REFERENCES households(id),
    user_id bigint NOT NULL REFERENCES users(id),
    role text NOT NULL CHECK (role IN ('owner','member')),
    active boolean NOT NULL DEFAULT true CHECK (active OR role='member'),
    PRIMARY KEY (household_id,user_id)
);
CREATE INDEX household_members_user_idx ON household_members(user_id);
CREATE TABLE categories (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    UNIQUE (household_id,id)
);
CREATE UNIQUE INDEX category_name_idx ON categories(household_id,lower(name));
CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    kind text NOT NULL CHECK (kind IN ('checking','savings','credit','cash','other')),
    owner_id bigint,
    opening_cents bigint NOT NULL CHECK (opening_cents BETWEEN -100000000000 AND 100000000000),
    UNIQUE (household_id,id),
    FOREIGN KEY (household_id,owner_id) REFERENCES household_members(household_id,user_id)
);
CREATE UNIQUE INDEX account_name_idx ON accounts(household_id,lower(name));
CREATE TABLE income_sources (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    user_id bigint NOT NULL,
    month date NOT NULL CHECK (extract(day from month)=1),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
    FOREIGN KEY (household_id,user_id) REFERENCES household_members(household_id,user_id)
);
CREATE INDEX income_month_idx ON income_sources(household_id,month);
CREATE TABLE monthly_budgets (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    category_id bigint NOT NULL,
    month date NOT NULL CHECK (extract(day from month)=1),
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
    UNIQUE (household_id,category_id,month),
    FOREIGN KEY (household_id,category_id) REFERENCES categories(household_id,id)
);
CREATE TABLE bills (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    account_id bigint NOT NULL,
    category_id bigint,
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
    due_day integer NOT NULL CHECK (due_day BETWEEN 1 AND 31),
    start_month date NOT NULL CHECK (extract(day from start_month)=1),
    active boolean NOT NULL DEFAULT true,
    UNIQUE (household_id,id),
    FOREIGN KEY (household_id,account_id) REFERENCES accounts(household_id,id),
    FOREIGN KEY (household_id,category_id) REFERENCES categories(household_id,id)
);
CREATE TABLE transactions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    account_id bigint NOT NULL,
    to_account_id bigint,
    category_id bigint,
    occurred_on date NOT NULL,
    description text NOT NULL CHECK (length(description) BETWEEN 1 AND 200),
    kind text NOT NULL CHECK (kind IN ('income','expense','transfer')),
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
    paid_by bigint,
    split_method text NOT NULL DEFAULT 'none' CHECK (split_method IN ('none','equal','income','custom')),
    split_weights jsonb NOT NULL DEFAULT '{}',
    bill_id bigint,
    bill_month date,
    UNIQUE (household_id,id),
    UNIQUE (household_id,bill_id,bill_month),
    FOREIGN KEY (household_id,account_id) REFERENCES accounts(household_id,id),
    FOREIGN KEY (household_id,to_account_id) REFERENCES accounts(household_id,id),
    FOREIGN KEY (household_id,category_id) REFERENCES categories(household_id,id),
    FOREIGN KEY (household_id,paid_by) REFERENCES household_members(household_id,user_id),
    FOREIGN KEY (household_id,bill_id) REFERENCES bills(household_id,id),
    CHECK ((kind='transfer' AND to_account_id IS NOT NULL AND account_id<>to_account_id AND category_id IS NULL) OR (kind<>'transfer' AND to_account_id IS NULL)),
    CHECK ((split_method='none' AND paid_by IS NULL) OR (split_method<>'none' AND kind='expense' AND paid_by IS NOT NULL)),
    CHECK ((bill_id IS NULL AND bill_month IS NULL) OR (bill_id IS NOT NULL AND bill_month IS NOT NULL AND kind='expense' AND extract(day from bill_month)=1))
);
CREATE INDEX transactions_month_idx ON transactions(household_id,occurred_on);
CREATE TABLE expense_allocations (
    household_id bigint NOT NULL,
    transaction_id bigint NOT NULL,
    user_id bigint NOT NULL,
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 0 AND 100000000000),
    PRIMARY KEY (transaction_id,user_id),
    FOREIGN KEY (household_id,transaction_id) REFERENCES transactions(household_id,id) ON DELETE CASCADE,
    FOREIGN KEY (household_id,user_id) REFERENCES household_members(household_id,user_id)
);
CREATE TABLE settlements (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    household_id bigint NOT NULL REFERENCES households(id),
    from_user_id bigint NOT NULL,
    to_user_id bigint NOT NULL,
    occurred_on date NOT NULL,
    amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
    note text NOT NULL DEFAULT '' CHECK(length(note)<=200),
    FOREIGN KEY (household_id,from_user_id) REFERENCES household_members(household_id,user_id),
    FOREIGN KEY (household_id,to_user_id) REFERENCES household_members(household_id,user_id),
    CHECK(from_user_id<>to_user_id)
);
CREATE INDEX settlement_month_idx ON settlements(household_id,occurred_on);
CREATE TABLE import_receipts (
    household_id bigint NOT NULL,
    account_id bigint NOT NULL,
    digest bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (household_id,account_id,digest),
    FOREIGN KEY (household_id,account_id) REFERENCES accounts(household_id,id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE import_receipts, settlements, expense_allocations, transactions, bills, monthly_budgets, income_sources, accounts, categories, household_members, households;
