CREATE TABLE IF NOT EXISTS rooms (
 id text PRIMARY KEY,
 owner_id bigint NOT NULL REFERENCES accounts,
 status text NOT NULL DEFAULT 'waiting',
 settings jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS room_codes (
 room_id text PRIMARY KEY REFERENCES rooms ON DELETE CASCADE,
 code text NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9]{4}$')
);
CREATE TABLE IF NOT EXISTS room_code_attempts (
 user_id bigint PRIMARY KEY REFERENCES accounts ON DELETE CASCADE,
 since timestamptz NOT NULL DEFAULT now(),
 attempts int NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS seats (
 room_id text NOT NULL REFERENCES rooms ON DELETE CASCADE,
 seat int NOT NULL CHECK(seat BETWEEN 0 AND 4),
 user_id bigint NOT NULL UNIQUE REFERENCES accounts,
 PRIMARY KEY(room_id,seat)
);
ALTER TABLE rooms ADD COLUMN IF NOT EXISTS revision bigint NOT NULL DEFAULT 1;
ALTER TABLE seats ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE seats ADD COLUMN IF NOT EXISTS bot_id text UNIQUE;
ALTER TABLE seats ADD COLUMN IF NOT EXISTS bot_model text;
DO $$ BEGIN
 IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='seats'::regclass AND conname='seat_occupant') THEN
  ALTER TABLE seats ADD CONSTRAINT seat_occupant CHECK (
   (user_id IS NOT NULL AND bot_id IS NULL AND bot_model IS NULL) OR
   (user_id IS NULL AND bot_id IS NOT NULL AND bot_model IS NOT NULL)
  );
 END IF;
END $$;
CREATE TABLE IF NOT EXISTS lobby_messages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES accounts,
 body text NOT NULL,
 sent_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS games (
 room_id text PRIMARY KEY REFERENCES rooms,
 state jsonb NOT NULL,
 version bigint NOT NULL,
 next_check timestamptz
);
CREATE INDEX IF NOT EXISTS active_game_checks ON games(next_check) WHERE next_check IS NOT NULL;
ALTER TABLE games ADD COLUMN IF NOT EXISTS bot_ticket text;
CREATE TABLE IF NOT EXISTS bot_quotes (
 room_id text NOT NULL REFERENCES games ON DELETE CASCADE,
 seat int NOT NULL,
 partner int NOT NULL,
 terms jsonb NOT NULL,
 valid_round int NOT NULL,
 PRIMARY KEY(room_id,seat,partner)
);
CREATE TABLE IF NOT EXISTS bot_memory (
 room_id text NOT NULL REFERENCES games ON DELETE CASCADE,
 seat int NOT NULL,
 note text NOT NULL,
 PRIMARY KEY(room_id,seat)
);
CREATE TABLE IF NOT EXISTS bot_calls (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 room_id text NOT NULL REFERENCES games ON DELETE CASCADE,
 seat int NOT NULL,
 model text NOT NULL,
 chat boolean NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 input_tokens integer NOT NULL DEFAULT 0,
 output_tokens integer NOT NULL DEFAULT 0,
 status text NOT NULL DEFAULT 'pending'
);
CREATE INDEX IF NOT EXISTS bot_calls_daily ON bot_calls(created_at);
CREATE INDEX IF NOT EXISTS bot_calls_room ON bot_calls(room_id,seat,created_at);
CREATE TABLE IF NOT EXISTS replay_frames (
 room_id text NOT NULL REFERENCES games ON DELETE CASCADE,
 version bigint NOT NULL,
 frame jsonb NOT NULL,
 PRIMARY KEY(room_id,version)
);
ALTER TABLE replay_frames ADD COLUMN IF NOT EXISTS decision jsonb;
CREATE SEQUENCE IF NOT EXISTS replay_result_seq;
CREATE TABLE IF NOT EXISTS replay_analysis (
 room_id text NOT NULL,
 version bigint NOT NULL,
 algorithm text NOT NULL,
 available_at timestamptz NOT NULL DEFAULT now(),
 result jsonb,
 result_id bigint,
 PRIMARY KEY(room_id,version,algorithm),
 FOREIGN KEY(room_id,version) REFERENCES replay_frames ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS analysis_pending ON replay_analysis(algorithm,available_at,version) WHERE result IS NULL;
CREATE TABLE IF NOT EXISTS game_receipts (
 room_id text NOT NULL REFERENCES games,
 user_id bigint NOT NULL REFERENCES accounts,
 command_id uuid NOT NULL,
 PRIMARY KEY (room_id,user_id,command_id)
);
CREATE TABLE IF NOT EXISTS presence (
 room_id text NOT NULL,
 user_id bigint NOT NULL REFERENCES accounts,
 seen_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(room_id,user_id)
);
CREATE TABLE IF NOT EXISTS game_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 room_id text NOT NULL REFERENCES games ON DELETE CASCADE,
 message_id text NOT NULL,
 version bigint NOT NULL,
 body jsonb NOT NULL,
 UNIQUE(room_id,message_id)
);
CREATE INDEX IF NOT EXISTS game_event_order ON game_events(room_id,id);
CREATE TABLE IF NOT EXISTS matchmaking (
 user_id bigint PRIMARY KEY REFERENCES accounts ON DELETE CASCADE,
 queued_at timestamptz NOT NULL DEFAULT now(),
 seen_at timestamptz NOT NULL DEFAULT now()
);
