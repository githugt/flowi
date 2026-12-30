-- The tables of data/shop.sqlite (rebuild it with: sqlite3 data/shop.sqlite < data/shop.sql).
-- The same script loads them into a PostgreSQL database.
DROP TABLE IF EXISTS orders;
CREATE TABLE orders (
  id          INTEGER PRIMARY KEY,
  customer    TEXT    NOT NULL,
  total_cents INTEGER NOT NULL
);
INSERT INTO orders (id, customer, total_cents) VALUES
  (1, 'Ada', 1250),
  (2, 'Grace', 4200),
  (3, 'Ada', 800),
  (4, 'Luis', 990);
