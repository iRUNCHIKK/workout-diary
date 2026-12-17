.PHONY: up down logs rebuild tidy test-workout test-stats test test-grpc coverage

up:
	docker compose up -d --build

down:
	docker compose down -v

logs:
	docker compose logs -f --tail=100

rebuild:
	docker compose down -v
	docker compose up -d --build

tidy:
	cd workout && go mod tidy
	cd stats && go mod tidy

test-workout:
	cd workout && go test ./...

test-stats:
	cd stats && go test ./...

test: test-workout test-stats

test-grpc:
	@echo "== Workout -> Stats synchronous gRPC via REST aggregation =="
	curl -fsS http://localhost:8082/api/v1/dashboard/overview
	@echo "== grpcurl list =="
	grpcurl -plaintext localhost:9083 list
	@echo "== GetOverview =="
	grpcurl -plaintext localhost:9083 stats.v1.StatsService/GetOverview

# Cross-platform coverage check: no awk, shell variables or Unix-only utilities.
coverage:
	cd workout && go run ../tools/coverage/main.go 50
