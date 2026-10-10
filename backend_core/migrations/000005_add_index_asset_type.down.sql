DELETE FROM symbols WHERE asset_type = 'index';
ALTER TABLE symbols DROP CONSTRAINT symbols_asset_type_check;
ALTER TABLE symbols ADD CONSTRAINT symbols_asset_type_check
    CHECK (asset_type IN ('stock', 'crypto'));
