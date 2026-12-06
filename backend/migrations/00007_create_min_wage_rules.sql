-- Minimum wages (upah minimum) per region: platform tables, no tenant_id,
-- read-only for hris_app, maintained through migrations like every rule_*
-- table (CLAUDE.md rule 3).
--
-- min_wage_regions lists the regions a branch can point at
-- (branches.min_wage_region_code). rule_min_wages holds the dated amounts;
-- the value in force on a day is the row with the latest effective_from on
-- or before it.
--
-- Seeded here: the 38 provinces (UMP) with their ISO 3166-2:ID codes.
-- Regencies and cities (UMK) and the amounts are not seeded yet: they need
-- a verified source (docs/08-open-questions.md) and land with the rule
-- seeds of HRIS-023.

-- +goose Up

CREATE TABLE min_wage_regions (
    -- Province: ISO 3166-2:ID (ID-JB). Regency or city: ISO code of its
    -- province plus the BPS code, e.g. ID-JB-3273 for Kota Bandung.
    code     text PRIMARY KEY CHECK (code ~ '^ID-[A-Z]{2}(-[0-9]{4})?$'),
    name     text NOT NULL CHECK (btrim(name) <> ''),
    province text NOT NULL CHECK (btrim(province) <> ''),
    kind     text NOT NULL CHECK (kind IN ('province', 'regency_city'))
);

CREATE TABLE rule_min_wages (
    id             uuid    PRIMARY KEY DEFAULT gen_random_uuid(),
    region_code    text    NOT NULL REFERENCES min_wage_regions (code) ON DELETE RESTRICT,
    -- Monthly amount in whole rupiah.
    amount         bigint  NOT NULL CHECK (amount > 0),
    effective_from date    NOT NULL,
    UNIQUE (region_code, effective_from)
);

GRANT SELECT ON min_wage_regions, rule_min_wages TO hris_app;

INSERT INTO min_wage_regions (code, name, province, kind) VALUES
    ('ID-AC', 'Aceh', 'Aceh', 'province'),
    ('ID-SU', 'Sumatera Utara', 'Sumatera Utara', 'province'),
    ('ID-SB', 'Sumatera Barat', 'Sumatera Barat', 'province'),
    ('ID-RI', 'Riau', 'Riau', 'province'),
    ('ID-KR', 'Kepulauan Riau', 'Kepulauan Riau', 'province'),
    ('ID-JA', 'Jambi', 'Jambi', 'province'),
    ('ID-SS', 'Sumatera Selatan', 'Sumatera Selatan', 'province'),
    ('ID-BB', 'Kepulauan Bangka Belitung', 'Kepulauan Bangka Belitung', 'province'),
    ('ID-BE', 'Bengkulu', 'Bengkulu', 'province'),
    ('ID-LA', 'Lampung', 'Lampung', 'province'),
    ('ID-JK', 'DKI Jakarta', 'DKI Jakarta', 'province'),
    ('ID-JB', 'Jawa Barat', 'Jawa Barat', 'province'),
    ('ID-BT', 'Banten', 'Banten', 'province'),
    ('ID-JT', 'Jawa Tengah', 'Jawa Tengah', 'province'),
    ('ID-YO', 'DI Yogyakarta', 'DI Yogyakarta', 'province'),
    ('ID-JI', 'Jawa Timur', 'Jawa Timur', 'province'),
    ('ID-BA', 'Bali', 'Bali', 'province'),
    ('ID-NB', 'Nusa Tenggara Barat', 'Nusa Tenggara Barat', 'province'),
    ('ID-NT', 'Nusa Tenggara Timur', 'Nusa Tenggara Timur', 'province'),
    ('ID-KB', 'Kalimantan Barat', 'Kalimantan Barat', 'province'),
    ('ID-KT', 'Kalimantan Tengah', 'Kalimantan Tengah', 'province'),
    ('ID-KS', 'Kalimantan Selatan', 'Kalimantan Selatan', 'province'),
    ('ID-KI', 'Kalimantan Timur', 'Kalimantan Timur', 'province'),
    ('ID-KU', 'Kalimantan Utara', 'Kalimantan Utara', 'province'),
    ('ID-SA', 'Sulawesi Utara', 'Sulawesi Utara', 'province'),
    ('ID-ST', 'Sulawesi Tengah', 'Sulawesi Tengah', 'province'),
    ('ID-SN', 'Sulawesi Selatan', 'Sulawesi Selatan', 'province'),
    ('ID-SG', 'Sulawesi Tenggara', 'Sulawesi Tenggara', 'province'),
    ('ID-GO', 'Gorontalo', 'Gorontalo', 'province'),
    ('ID-SR', 'Sulawesi Barat', 'Sulawesi Barat', 'province'),
    ('ID-MA', 'Maluku', 'Maluku', 'province'),
    ('ID-MU', 'Maluku Utara', 'Maluku Utara', 'province'),
    ('ID-PA', 'Papua', 'Papua', 'province'),
    ('ID-PB', 'Papua Barat', 'Papua Barat', 'province'),
    ('ID-PS', 'Papua Selatan', 'Papua Selatan', 'province'),
    ('ID-PT', 'Papua Tengah', 'Papua Tengah', 'province'),
    ('ID-PE', 'Papua Pegunungan', 'Papua Pegunungan', 'province'),
    ('ID-PD', 'Papua Barat Daya', 'Papua Barat Daya', 'province');

-- +goose Down
DROP TABLE rule_min_wages;
DROP TABLE min_wage_regions;
