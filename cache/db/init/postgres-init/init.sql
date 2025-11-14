-- init.sql: create users table and seed sample data
CREATE TABLE IF NOT EXISTS users (
  id SERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE
);

-- insert sample data
INSERT INTO users (name, email)
SELECT
  'User ' || gs.i,
  'user' || gs.i || '@example.com'
FROM generate_series(1,1000000) AS gs(i)
ON CONFLICT DO NOTHING;
