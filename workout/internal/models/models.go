package models

import "time"

type Exercise struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	MuscleGroup string    `json:"muscle_group"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Set struct {
	ID                int64     `json:"id"`
	WorkoutExerciseID int64     `json:"workout_exercise_id"`
	SetNumber         int       `json:"set_number"`
	WeightKg          float64   `json:"weight_kg"`
	Reps              int       `json:"reps"`
	Comment           string    `json:"comment"`
	CreatedAt         time.Time `json:"created_at"`
}

func (s Set) Volume() float64 { return s.WeightKg * float64(s.Reps) }

type WorkoutExercise struct {
	ID           int64  `json:"id"`
	WorkoutID    int64  `json:"workout_id"`
	ExerciseID   int64  `json:"exercise_id"`
	ExerciseName string `json:"exercise_name"`
	MuscleGroup  string `json:"muscle_group"`
	Position     int    `json:"position"`
	Sets         []Set  `json:"sets"`
}

func (we WorkoutExercise) TotalVolume() float64 {
	var v float64
	for _, s := range we.Sets {
		v += s.Volume()
	}
	return v
}

func (we WorkoutExercise) MaxWeight() float64 {
	var m float64
	for _, s := range we.Sets {
		if s.WeightKg > m {
			m = s.WeightKg
		}
	}
	return m
}

type Workout struct {
	ID          int64             `json:"id"`
	UserID      int64             `json:"user_id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      string            `json:"status"`
	Date        time.Time         `json:"date"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	CompletedAt *time.Time        `json:"completed_at,omitempty"`
	Exercises   []WorkoutExercise `json:"exercises"`
	TotalVolume float64           `json:"total_volume"`
}

func (w *Workout) CalcVolume() float64 {
	var v float64
	for _, e := range w.Exercises {
		v += e.TotalVolume()
	}
	w.TotalVolume = v
	return v
}

type OutboxEvent struct {
	ID          int64
	EventID     string
	EventType   string
	Payload     []byte
	CreatedAt   time.Time
	PublishedAt *time.Time
}
