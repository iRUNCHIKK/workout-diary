package models

import (
	"math"
	"testing"
)

func TestSetVolume(t *testing.T) {
	set := Set{WeightKg: 42.5, Reps: 8}
	if got, want := set.Volume(), 340.0; got != want {
		t.Fatalf("Volume() = %v, want %v", got, want)
	}
}

func TestWorkoutExerciseAggregates(t *testing.T) {
	exercise := WorkoutExercise{Sets: []Set{
		{WeightKg: 40, Reps: 10},
		{WeightKg: 50, Reps: 8},
		{WeightKg: 45, Reps: 6},
	}}
	if got, want := exercise.TotalVolume(), 1070.0; got != want {
		t.Errorf("TotalVolume() = %v, want %v", got, want)
	}
	if got, want := exercise.MaxWeight(), 50.0; got != want {
		t.Errorf("MaxWeight() = %v, want %v", got, want)
	}
}

func TestWorkoutCalcVolume(t *testing.T) {
	workout := Workout{Exercises: []WorkoutExercise{
		{Sets: []Set{{WeightKg: 20, Reps: 10}}},
		{Sets: []Set{{WeightKg: 30, Reps: 5}}},
	}}
	if got, want := workout.CalcVolume(), 350.0; got != want {
		t.Fatalf("CalcVolume() = %v, want %v", got, want)
	}
	if math.Abs(workout.TotalVolume-350) > 0.0001 {
		t.Fatalf("TotalVolume field = %v", workout.TotalVolume)
	}
}

func TestEmptyAggregates(t *testing.T) {
	if got := (WorkoutExercise{}).TotalVolume(); got != 0 {
		t.Errorf("empty TotalVolume() = %v, want 0", got)
	}
	if got := (WorkoutExercise{}).MaxWeight(); got != 0 {
		t.Errorf("empty MaxWeight() = %v, want 0", got)
	}
	if got := (&Workout{}).CalcVolume(); got != 0 {
		t.Errorf("empty CalcVolume() = %v, want 0", got)
	}
}
