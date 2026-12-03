-- Run ONCE in phpMyAdmin (SQL tab) on your EXISTING Coffeeshop1 database.
-- Nothing is deleted: existing products and users are kept.
USE Coffeeshop1;

-- 1. New table: categories (the "majors" table of the tutorial)
CREATE TABLE IF NOT EXISTS categories (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE
);
INSERT IGNORE INTO categories (name) VALUES ('Coffee'), ('Non-Coffee'), ('Pastry');

-- 2. product.category_id -> categories.id (existing rows start in 'Coffee', id 1)
ALTER TABLE product ADD COLUMN IF NOT EXISTS category_id INT NOT NULL DEFAULT 1;
ALTER TABLE product
    ADD CONSTRAINT fk_product_category
    FOREIGN KEY (category_id) REFERENCES categories(id)
    ON DELETE RESTRICT;

-- 3. users: allow the customer role, room for bcrypt hashes, unique usernames
ALTER TABLE users MODIFY password VARCHAR(255) NOT NULL;
ALTER TABLE users MODIFY role ENUM('admin', 'staff', 'customer') NOT NULL DEFAULT 'customer';
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username ON users (username);
