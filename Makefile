.PHONY: test dev-backend dev-frontend docker-build migrate
test:
	cd backend && go test -mod=mod ./...
	cd frontend && npm install && npm test
dev-backend:
	cd backend && go run -mod=mod ./cmd/commoncents
dev-frontend:
	cd frontend && npm install && npm run dev
docker-build:
	docker build -t commoncents:dev .
migrate:
	cd backend && go run github.com/pressly/goose/v3/cmd/goose@v3.24.3 -dir migrations postgres "$$DATABASE_URL" up
