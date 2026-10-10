-- Phân quyền lưu trong DB, Entra External ID chỉ lo đăng nhập (không dùng App Roles của Entra).
CREATE TABLE roles (
    id   VARCHAR(36) PRIMARY KEY,
    name VARCHAR(20) NOT NULL UNIQUE
);

INSERT INTO roles (id, name) VALUES
    (gen_random_uuid()::text, 'user'),
    (gen_random_uuid()::text, 'admin');

-- Người dùng đã đăng nhập ít nhất 1 lần, map id nội bộ <-> claim "oid" trong token Entra.
-- Thông tin cá nhân (email, tên) không lưu ở đây, lấy từ Entra khi cần.
CREATE TABLE principals (
    id        VARCHAR(36) PRIMARY KEY,
    entra_oid VARCHAR(36) NOT NULL UNIQUE
);

CREATE TABLE principal_roles (
    principal_id VARCHAR(36) NOT NULL REFERENCES principals (id) ON DELETE CASCADE,
    role_id      VARCHAR(36) NOT NULL REFERENCES roles (id),
    PRIMARY KEY (principal_id, role_id)
);
