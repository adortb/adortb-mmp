-- MMP 移动归因服务数据表

CREATE TABLE IF NOT EXISTS mmp_clicks (
    click_id         VARCHAR(64) PRIMARY KEY,
    campaign_id      BIGINT,
    creative_id      BIGINT,
    publisher_id     BIGINT,
    advertiser_id    BIGINT,
    device_id        VARCHAR(128),
    ip               VARCHAR(64),
    user_agent       TEXT,
    os               VARCHAR(30),
    device_model     VARCHAR(128),
    country          VARCHAR(10),
    click_time       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deep_link        TEXT,
    fingerprint_hash VARCHAR(128)
);

CREATE INDEX IF NOT EXISTS idx_click_fp     ON mmp_clicks(fingerprint_hash, click_time DESC);
CREATE INDEX IF NOT EXISTS idx_click_device ON mmp_clicks(device_id, click_time DESC);

CREATE TABLE IF NOT EXISTS mmp_impressions (
    impression_id    VARCHAR(64) PRIMARY KEY,
    campaign_id      BIGINT,
    creative_id      BIGINT,
    device_id        VARCHAR(128),
    fingerprint_hash VARCHAR(128),
    impression_time  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_imp_fp ON mmp_impressions(fingerprint_hash, impression_time DESC);

CREATE TABLE IF NOT EXISTS mmp_installs (
    install_id   VARCHAR(64) PRIMARY KEY,
    app_id       VARCHAR(128) NOT NULL,
    device_id    VARCHAR(128),
    ip           VARCHAR(64),
    user_agent   TEXT,
    install_time TIMESTAMPTZ NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    first_open   BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS mmp_attributions (
    id               BIGSERIAL PRIMARY KEY,
    install_id       VARCHAR(64) NOT NULL REFERENCES mmp_installs(install_id),
    click_id         VARCHAR(64),
    impression_id    VARCHAR(64),
    attribution_type VARCHAR(20) NOT NULL,
    campaign_id      BIGINT,
    attributed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_attr_install ON mmp_attributions(install_id);

CREATE TABLE IF NOT EXISTS mmp_postback_configs (
    id            BIGSERIAL PRIMARY KEY,
    advertiser_id BIGINT NOT NULL,
    event         VARCHAR(30) NOT NULL,
    url           TEXT NOT NULL,
    method        VARCHAR(10) NOT NULL DEFAULT 'GET',
    template      TEXT
);

CREATE INDEX IF NOT EXISTS idx_postback_advertiser ON mmp_postback_configs(advertiser_id, event);

CREATE TABLE IF NOT EXISTS mmp_skan_postbacks (
    id                    BIGSERIAL PRIMARY KEY,
    version               VARCHAR(10),
    ad_network_id         VARCHAR(64),
    campaign_id           INT,
    transaction_id        VARCHAR(128),
    attribution_signature TEXT,
    source_app_id         VARCHAR(64),
    app_id                VARCHAR(64),
    conversion_value      INT,
    received_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
