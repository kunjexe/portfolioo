-- One row per allowed ping. Never store the raw IP (GDPR): client_hash is sha256(salt + ip).
create table pings (
    id          bigint generated always as identity primary key,
    client_hash text        not null,
    created_at  timestamptz not null default now()
);
