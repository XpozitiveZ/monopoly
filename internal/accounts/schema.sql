CREATE TABLE IF NOT EXISTS accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text UNIQUE,
    nick text NOT NULL,
    nick_key text NOT NULL UNIQUE,
    password_hash bytea,
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE accounts ALTER COLUMN email DROP NOT NULL, ALTER COLUMN password_hash DROP NOT NULL;
CREATE TABLE IF NOT EXISTS account_identities (
    user_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    provider text NOT NULL,
    subject text NOT NULL,
    PRIMARY KEY(provider,subject),
    UNIQUE(user_id,provider)
);

CREATE TABLE IF NOT EXISTS account_sessions (
    digest bytea PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_by_user ON account_sessions(user_id, expires_at);
CREATE INDEX IF NOT EXISTS sessions_expiry ON account_sessions(expires_at);

CREATE TABLE IF NOT EXISTS oauth_flows (
    state bytea PRIMARY KEY,
    browser bytea NOT NULL,
    provider text NOT NULL,
    verifier text NOT NULL,
    imports jsonb NOT NULL,
    link_session bytea REFERENCES account_sessions(digest) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL DEFAULT now()+interval '10 minutes'
);
CREATE INDEX IF NOT EXISTS oauth_expiry ON oauth_flows(expires_at);
CREATE TABLE IF NOT EXISTS oauth_signups (
    digest bytea PRIMARY KEY,
    provider text NOT NULL,
    subject text NOT NULL,
    nick text NOT NULL,
    email text NOT NULL,
    avatar bytea,
    expires_at timestamptz NOT NULL DEFAULT now()+interval '10 minutes'
);
CREATE INDEX IF NOT EXISTS signup_expiry ON oauth_signups(expires_at);

-- A single directed row is a request. Only reciprocal rows make friends.
CREATE TABLE IF NOT EXISTS friend_requests (
    sender bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    recipient bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    PRIMARY KEY (sender, recipient),
    CHECK (sender <> recipient)
);
CREATE INDEX IF NOT EXISTS friend_inbox ON friend_requests(recipient, sender);
CREATE OR REPLACE VIEW friends AS
SELECT a.sender AS user_id, a.recipient AS friend_id
FROM friend_requests a JOIN friend_requests b
 ON b.sender=a.recipient AND b.recipient=a.sender;

CREATE TABLE IF NOT EXISTS password_resets (
    user_id bigint PRIMARY KEY REFERENCES accounts ON DELETE CASCADE,
    digest bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL
);

-- One immutable result per participant; private room identifiers are not
-- exposed in another account's match history.
CREATE TABLE IF NOT EXISTS match_results (
    room_id text NOT NULL,
    user_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    finished_at timestamptz NOT NULL,
    won boolean NOT NULL,
    capital bigint NOT NULL,
    score bigint NOT NULL,
    PRIMARY KEY (room_id,user_id)
);
CREATE INDEX IF NOT EXISTS matches_by_user ON match_results(user_id,finished_at DESC);
CREATE INDEX IF NOT EXISTS matches_by_week ON match_results(finished_at DESC);

CREATE TABLE IF NOT EXISTS profile_media (
    user_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('avatar','cover')),
    revision bigint GENERATED ALWAYS AS IDENTITY,
    data bytea NOT NULL,
    PRIMARY KEY (user_id,kind)
);
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS avatar_seed uuid NOT NULL DEFAULT gen_random_uuid();
CREATE OR REPLACE VIEW account_cards AS
SELECT a.id,a.nick,a.nick_key,
 coalesce('/api/v1/media/'||a.id||'/avatar?v='||av.revision,
          '/api/v1/identicons/'||a.avatar_seed) AS avatar,
 '/api/v1/media/'||a.id||'/cover?v='||cv.revision AS cover
FROM accounts a
LEFT JOIN profile_media av ON av.user_id=a.id AND av.kind='avatar'
LEFT JOIN profile_media cv ON cv.user_id=a.id AND cv.kind='cover';

CREATE TABLE IF NOT EXISTS account_blocks (
 owner_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
 blocked_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
 PRIMARY KEY(owner_id,blocked_id),
 CHECK(owner_id<>blocked_id)
);
CREATE TABLE IF NOT EXISTS direct_messages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sender bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
 recipient bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
 body text NOT NULL,
 sent_at timestamptz NOT NULL DEFAULT now(),
 read_at timestamptz,
 CHECK(sender<>recipient)
);
CREATE INDEX IF NOT EXISTS dm_inbox ON direct_messages(recipient,sender,id DESC);
CREATE INDEX IF NOT EXISTS dm_unread ON direct_messages(recipient,sender,id DESC) WHERE read_at IS NULL;
CREATE INDEX IF NOT EXISTS dm_outbox ON direct_messages(sender,recipient,id DESC);
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS rating integer NOT NULL DEFAULT 1200;
UPDATE accounts SET rating=LEAST(5000,GREATEST(0,rating)) WHERE rating NOT BETWEEN 0 AND 5000;
ALTER TABLE match_results ADD COLUMN IF NOT EXISTS rating_delta integer NOT NULL DEFAULT 0;
