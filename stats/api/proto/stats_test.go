package statsv1

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// TestGeneratedMessages exercises the generated protobuf message helpers.
// These files are part of the stats module and are included in its coverage
// denominator, so keeping their public helpers covered is useful as well.
func TestGeneratedMessages(t *testing.T) {
	messages := []interface {
		Reset()
		String() string
		ProtoReflect() protoreflect.Message
		Descriptor() ([]byte, []int)
	}{
		&GetOverviewRequest{},
		&OverviewResponse{UserId: "u", TotalWorkouts: 2, TotalSets: 3, TotalVolume: 4.5, PersonalRecordsCount: 1, LastWorkoutAt: "2026-12-17T00:00:00Z"},
		&GetRecordsRequest{},
		&PersonalRecord{ExerciseId: "e", ExerciseName: "Squat", RecordType: "weight", Value: 100, WorkoutId: "w", AchievedAt: "2026-12-17T00:00:00Z"},
		&RecordsResponse{Records: []*PersonalRecord{{ExerciseId: "e"}}},
		&GetHistoryRequest{},
		&WorkoutSummary{WorkoutId: "w", UserId: "u", Title: "Legs", CompletedAt: "2026-12-17T00:00:00Z", TotalVolume: 10, TotalSets: 2, TotalExercises: 1},
		&HistoryResponse{Workouts: []*WorkoutSummary{{WorkoutId: "w"}}},
		&GetProgressRequest{ExerciseId: "e"},
		&ProgressPoint{WorkoutId: "w", CompletedAt: "2026-12-17T00:00:00Z", MaxWeightKg: 90, ExerciseVolume: 450, TotalReps: 5, TotalSets: 1},
		&ProgressResponse{ExerciseId: "e", ExerciseName: "Squat", Points: []*ProgressPoint{{WorkoutId: "w"}}},
	}

	for _, message := range messages {
		message.String()
		message.ProtoReflect()
		message.Descriptor()
		message.Reset()
		message.String()
	}
}

func TestGeneratedMessageGetters(t *testing.T) {
	o := &OverviewResponse{UserId: "u", TotalWorkouts: 2, TotalSets: 3, TotalVolume: 4.5, PersonalRecordsCount: 1, LastWorkoutAt: "at"}
	if o.GetUserId() != "u" || o.GetTotalWorkouts() != 2 || o.GetTotalSets() != 3 || o.GetTotalVolume() != 4.5 || o.GetPersonalRecordsCount() != 1 || o.GetLastWorkoutAt() != "at" {
		t.Fatal("overview getters returned unexpected values")
	}
	var nilOverview *OverviewResponse
	if nilOverview.GetUserId() != "" || nilOverview.GetTotalWorkouts() != 0 || nilOverview.GetTotalSets() != 0 || nilOverview.GetTotalVolume() != 0 || nilOverview.GetPersonalRecordsCount() != 0 || nilOverview.GetLastWorkoutAt() != "" {
		t.Fatal("nil overview getters returned unexpected values")
	}

	r := &PersonalRecord{ExerciseId: "e", ExerciseName: "Squat", RecordType: "weight", Value: 100, WorkoutId: "w", AchievedAt: "at"}
	if r.GetExerciseId() != "e" || r.GetExerciseName() != "Squat" || r.GetRecordType() != "weight" || r.GetValue() != 100 || r.GetWorkoutId() != "w" || r.GetAchievedAt() != "at" {
		t.Fatal("record getters returned unexpected values")
	}
	var nilRecord *PersonalRecord
	if nilRecord.GetExerciseId() != "" || nilRecord.GetExerciseName() != "" || nilRecord.GetRecordType() != "" || nilRecord.GetValue() != 0 || nilRecord.GetWorkoutId() != "" || nilRecord.GetAchievedAt() != "" {
		t.Fatal("nil record getters returned unexpected values")
	}

	if (&RecordsResponse{Records: []*PersonalRecord{r}}).GetRecords()[0] != r || (*RecordsResponse)(nil).GetRecords() != nil {
		t.Fatal("records response getter returned unexpected values")
	}
	w := &WorkoutSummary{WorkoutId: "w", UserId: "u", Title: "Legs", CompletedAt: "at", TotalVolume: 10, TotalSets: 2, TotalExercises: 1}
	if w.GetWorkoutId() != "w" || w.GetUserId() != "u" || w.GetTitle() != "Legs" || w.GetCompletedAt() != "at" || w.GetTotalVolume() != 10 || w.GetTotalSets() != 2 || w.GetTotalExercises() != 1 {
		t.Fatal("workout summary getters returned unexpected values")
	}
	var nilWorkout *WorkoutSummary
	if nilWorkout.GetWorkoutId() != "" || nilWorkout.GetUserId() != "" || nilWorkout.GetTitle() != "" || nilWorkout.GetCompletedAt() != "" || nilWorkout.GetTotalVolume() != 0 || nilWorkout.GetTotalSets() != 0 || nilWorkout.GetTotalExercises() != 0 {
		t.Fatal("nil workout summary getters returned unexpected values")
	}

	if (&HistoryResponse{Workouts: []*WorkoutSummary{w}}).GetWorkouts()[0] != w || (*HistoryResponse)(nil).GetWorkouts() != nil {
		t.Fatal("history response getter returned unexpected values")
	}
	pReq := &GetProgressRequest{ExerciseId: "e"}
	if pReq.GetExerciseId() != "e" || (*GetProgressRequest)(nil).GetExerciseId() != "" {
		t.Fatal("progress request getter returned unexpected values")
	}
	p := &ProgressPoint{WorkoutId: "w", CompletedAt: "at", MaxWeightKg: 90, ExerciseVolume: 450, TotalReps: 5, TotalSets: 1}
	if p.GetWorkoutId() != "w" || p.GetCompletedAt() != "at" || p.GetMaxWeightKg() != 90 || p.GetExerciseVolume() != 450 || p.GetTotalReps() != 5 || p.GetTotalSets() != 1 {
		t.Fatal("progress point getters returned unexpected values")
	}
	var nilPoint *ProgressPoint
	if nilPoint.GetWorkoutId() != "" || nilPoint.GetCompletedAt() != "" || nilPoint.GetMaxWeightKg() != 0 || nilPoint.GetExerciseVolume() != 0 || nilPoint.GetTotalReps() != 0 || nilPoint.GetTotalSets() != 0 {
		t.Fatal("nil progress point getters returned unexpected values")
	}
	pr := &ProgressResponse{ExerciseId: "e", ExerciseName: "Squat", Points: []*ProgressPoint{p}}
	if pr.GetExerciseId() != "e" || pr.GetExerciseName() != "Squat" || pr.GetPoints()[0] != p {
		t.Fatal("progress response getters returned unexpected values")
	}
	var nilResponse *ProgressResponse
	if nilResponse.GetExerciseId() != "" || nilResponse.GetExerciseName() != "" || nilResponse.GetPoints() != nil {
		t.Fatal("nil progress response getters returned unexpected values")
	}
}
