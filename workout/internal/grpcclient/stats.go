// Package grpcclient содержит gRPC-клиенты для синхронного взаимодействия
// Workout Service с другими микросервисами.
package grpcclient

import (
	"context"
	"time"

	statsv1 "github.com/workout-diary/workout/internal/clients/statsv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// StatsClient предоставляет синхронный доступ к API сервиса статистики.
type StatsClient struct {
	conn   *grpc.ClientConn
	client statsv1.StatsServiceClient
}

func NewStatsClient(target string) (*StatsClient, error) {
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &StatsClient{conn: conn, client: statsv1.NewStatsServiceClient(conn)}, nil
}

func (c *StatsClient) GetOverview(ctx context.Context) (*statsv1.OverviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return c.client.GetOverview(ctx, &statsv1.GetOverviewRequest{})
}

func (c *StatsClient) Close() error {
	return c.conn.Close()
}
