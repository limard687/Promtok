-- Схема базы данных системы оформления заказа обуви Promtok (PostgreSQL).
-- Таблицы приведены к третьей нормальной форме, обеспечивается
-- ссылочная целостность через внешние ключи с ограничениями ON DELETE.
-- Согласованная схема именования: строчные названия таблиц и полей.

-- Пользователи системы (роли: клиент, менеджер, администратор).
-- Авторизация по ТЗ производится по логину из списка пользователей;
-- для зарегистрированных пользователей сохраняется хэш пароля.
CREATE TABLE IF NOT EXISTS users (
    id           BIGSERIAL PRIMARY KEY,
    login        TEXT        NOT NULL UNIQUE,
    first_name   TEXT        NOT NULL,
    last_name    TEXT        NOT NULL,
    middle_name  TEXT        NOT NULL DEFAULT '',
    role         TEXT        NOT NULL CHECK (role IN ('client', 'manager', 'admin'))
);

-- Категории обуви.
CREATE TABLE IF NOT EXISTS categories (
    id   BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

-- Модели обуви в каталоге.
CREATE TABLE IF NOT EXISTS models (
    id           BIGSERIAL PRIMARY KEY,
    category_id  BIGINT      NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    name         TEXT        NOT NULL,
    brand        TEXT        NOT NULL,
    composition  TEXT        NOT NULL DEFAULT '',
    description  TEXT        NOT NULL DEFAULT '',
    image_path   TEXT        NOT NULL DEFAULT '',
    base_price   BIGINT      NOT NULL CHECK (base_price >= 0)
);

-- Размерный ряд обуви.
CREATE TABLE IF NOT EXISTS sizes (
    id   BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

-- Доступное для заказа количество по сочетанию модель + размер (товарная позиция).
CREATE TABLE IF NOT EXISTS stock (
    id       BIGSERIAL PRIMARY KEY,
    model_id BIGINT  NOT NULL REFERENCES models (id) ON DELETE CASCADE,
    size_id  BIGINT  NOT NULL REFERENCES sizes (id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    UNIQUE (model_id, size_id)
);

-- Заказы.
CREATE TABLE IF NOT EXISTS orders (
    id             BIGSERIAL PRIMARY KEY,
    number         TEXT        NOT NULL UNIQUE,
    order_date     TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id        BIGINT      REFERENCES users (id) ON DELETE RESTRICT,
    status         TEXT        NOT NULL DEFAULT 'новый'
                   CHECK (status IN ('новый', 'в работе', 'готов к выдаче', 'отменён')),
    cancel_reason  TEXT        NOT NULL DEFAULT ''
);

-- Последовательно прирастающий номер заказа. Начинается с 1001, чтобы
-- номера выглядели естественно. nextval гарантирует уникальность даже
-- при одновременных заказах; при откате транзакции номер может пропускаться.
CREATE SEQUENCE IF NOT EXISTS orders_number_seq START WITH 1001 INCREMENT BY 1;

-- Товарные позиции заказа.
CREATE TABLE IF NOT EXISTS order_items (
    id         BIGSERIAL PRIMARY KEY,
    order_id   BIGINT  NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    model_id   BIGINT  NOT NULL REFERENCES models (id) ON DELETE RESTRICT,
    size_id    BIGINT  NOT NULL REFERENCES sizes (id) ON DELETE RESTRICT,
    quantity   INTEGER NOT NULL CHECK (quantity > 0),
    unit_price BIGINT  NOT NULL CHECK (unit_price >= 0)
);

-- Индекс для расчёта скидки: поиск заказов по модели в прошлом месяце.
CREATE INDEX IF NOT EXISTS idx_order_items_model ON order_items (model_id);
CREATE INDEX IF NOT EXISTS idx_orders_date ON orders (order_date);
CREATE INDEX IF NOT EXISTS idx_order_items_order ON order_items (order_id);

-- Миграция: удаление поля пароля (система регистрации удалена,
-- авторизация производится по логину из списка пользователей).
ALTER TABLE users DROP COLUMN IF EXISTS password_hash;
