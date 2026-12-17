CREATE TABLE processed_events (
    event_id VARCHAR(64) PRIMARY KEY,
    event_type VARCHAR(100) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE workout_summaries (
    workout_id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    title VARCHAR(255) NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL,
    total_volume DOUBLE PRECISION NOT NULL DEFAULT 0,
    total_sets INT NOT NULL DEFAULT 0,
    total_exercises INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ws_user ON workout_summaries(user_id);

CREATE TABLE exercise_progress (
    id SERIAL PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    exercise_id VARCHAR(64) NOT NULL,
    exercise_name VARCHAR(255) NOT NULL,
    workout_id VARCHAR(64) NOT NULL,
    completed_at TIMESTAMPTZ NOT NULL,
    max_weight_kg DOUBLE PRECISION NOT NULL DEFAULT 0,
    exercise_volume DOUBLE PRECISION NOT NULL DEFAULT 0,
    total_reps INT NOT NULL DEFAULT 0,
    total_sets INT NOT NULL DEFAULT 0,
    UNIQUE(user_id, exercise_id, workout_id)
);
CREATE INDEX idx_ep_user_ex ON exercise_progress(user_id, exercise_id);

CREATE TABLE personal_records (
    id SERIAL PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL,
    exercise_id VARCHAR(64) NOT NULL,
    exercise_name VARCHAR(255) NOT NULL,
    record_type VARCHAR(50) NOT NULL,
    value DOUBLE PRECISION NOT NULL,
    workout_id VARCHAR(64) NOT NULL,
    achieved_at TIMESTAMPTZ NOT NULL,
    UNIQUE(user_id, exercise_id, record_type)
);
CREATE INDEX idx_pr_user ON personal_records(user_id);
