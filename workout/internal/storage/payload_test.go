package storage

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/workout-diary/workout/internal/models"
)

func TestBuildPayloadContainsWorkoutAndExerciseMetrics(t *testing.T) {
	completed := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	workout := &models.Workout{
		ID: 15, UserID: 1, Title: "Strength", CompletedAt: &completed,
		Exercises: []models.WorkoutExercise{{
			ExerciseID: 3, ExerciseName: "Squat",
			Sets: []models.Set{{SetNumber: 1, WeightKg: 80, Reps: 5}, {SetNumber: 2, WeightKg: 90, Reps: 3}},
		}},
	}
	workout.CalcVolume()
	payload := buildPayload(workout)
	if payload["event_type"] != "workout.completed" || payload["workout_id"] != "15" || payload["user_id"] != "1" {
		t.Fatalf("unexpected event metadata: %#v", payload)
	}
	if payload["total_sets"] != 2 || payload["total_exercises"] != 1 || payload["total_volume"] != 670.0 {
		t.Fatalf("unexpected workout totals: %#v", payload)
	}
	if payload["event_id"] == "" {
		t.Fatal("event_id must be generated")
	}
	if _, err := json.Marshal(payload); err != nil {
		t.Fatalf("payload must be JSON serializable: %v", err)
	}
	exercises, ok := payload["exercises"].([]map[string]interface{})
	if !ok || len(exercises) != 1 {
		t.Fatalf("exercises = %#v", payload["exercises"])
	}
	if exercises[0]["exercise_name"] != "Squat" || exercises[0]["max_weight_kg"] != 90.0 || exercises[0]["volume"] != 670.0 {
		t.Fatalf("unexpected exercise metrics: %#v", exercises[0])
	}
}

func TestBuildPayloadHandlesEmptyWorkout(t *testing.T) {
	payload := buildPayload(&models.Workout{ID: 1, UserID: 1, Title: "Empty"})
	if payload["total_sets"] != 0 || payload["total_exercises"] != 0 || payload["total_volume"] != float64(0) {
		t.Fatalf("unexpected empty workout payload: %#v", payload)
	}
}
