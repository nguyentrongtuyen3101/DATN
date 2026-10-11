-- Danh sách mã yêu thích của từng người dùng (role user)
CREATE TABLE watchlist_items (
    principal_id VARCHAR(36) NOT NULL REFERENCES principals (id) ON DELETE CASCADE,
    symbol_id    VARCHAR(36) NOT NULL REFERENCES symbols (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (principal_id, symbol_id)
);
