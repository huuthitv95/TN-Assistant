CREATE TABLE IF NOT EXISTS speech_provider_checks(
    kind TEXT NOT NULL,
    provider TEXT NOT NULL,
    last_success_utc TEXT NOT NULL,
    PRIMARY KEY(kind,provider)
);
CREATE TABLE IF NOT EXISTS deepgram_usage(
    month_utc TEXT PRIMARY KEY,
    audio_ms INTEGER NOT NULL CHECK(audio_ms >= 0)
);
CREATE TABLE IF NOT EXISTS azure_tts_usage(
    month_utc TEXT PRIMARY KEY,
    chars INTEGER NOT NULL CHECK(chars >= 0)
);
CREATE TABLE IF NOT EXISTS managed_roads(
    rowid INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL,
    latitude REAL NOT NULL,
    longitude REAL NOT NULL,
    data TEXT NOT NULL
);
CREATE VIRTUAL TABLE IF NOT EXISTS managed_road_index USING rtree(
    id,min_lat,max_lat,min_lon,max_lon
);
INSERT OR REPLACE INTO managed_road_index(id,min_lat,max_lat,min_lon,max_lon)
SELECT rowid,latitude,latitude,longitude,longitude FROM managed_roads;
