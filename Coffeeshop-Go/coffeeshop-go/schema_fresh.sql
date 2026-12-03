-- Only for a brand-new setup (no Coffeeshop1 database yet).
CREATE DATABASE IF NOT EXISTS Coffeeshop1 CHARACTER SET utf8mb4;
USE Coffeeshop1;

CREATE TABLE categories (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE
);
INSERT INTO categories (name) VALUES ('Coffee'), ('Non-Coffee'), ('Pastry');

CREATE TABLE product (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    price DECIMAL(10,2) NOT NULL,
    url_image VARCHAR(255) NOT NULL,
    category_id INT NOT NULL,
    CONSTRAINT fk_product_category FOREIGN KEY (category_id)
        REFERENCES categories(id) ON DELETE RESTRICT
);

CREATE TABLE users (
    id INT AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(50) NOT NULL UNIQUE,
    password VARCHAR(255) NOT NULL,
    role ENUM('admin', 'staff', 'customer') NOT NULL DEFAULT 'customer'
);

INSERT INTO product (name, price, url_image, category_id) VALUES
('Espresso', 18000, 'https://images.unsplash.com/photo-1510707577719-ae7c14805e3a?w=200', 1),
('Cappuccino', 25000, 'https://images.unsplash.com/photo-1572442388796-11668a67e53d?w=200', 1),
('Croissant', 20000, 'https://images.unsplash.com/photo-1555507036-ab1f4038808a?w=200', 3);
