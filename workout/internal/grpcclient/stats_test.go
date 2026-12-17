package grpcclient

import (
	"context"
	"net"
	"testing"

	statsv1 "github.com/workout-diary/workout/internal/clients/statsv1"
	"google.golang.org/grpc"
)

type statsServerStub struct {
	statsv1.UnimplementedStatsServiceServer
}

func (statsServerStub) GetOverview(context.Context, *statsv1.GetOverviewRequest) (*statsv1.OverviewResponse, error) {
	return &statsv1.OverviewResponse{UserId: "1", TotalWorkouts: 4, TotalSets: 16, TotalVolume: 820}, nil
}

func TestStatsClientGetOverview(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	statsv1.RegisterStatsServiceServer(server, statsServerStub{})
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()

	client, err := NewStatsClient(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	got, err := client.GetOverview(context.Background())
	if err != nil {
		t.Fatalf("GetOverview() error = %v", err)
	}
	if got.GetTotalWorkouts() != 4 || got.GetTotalSets() != 16 || got.GetTotalVolume() != 820 {
		t.Fatalf("unexpected overview: %#v", got)
	}
}
