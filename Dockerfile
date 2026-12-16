FROM node:22-bookworm-slim AS frontend
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build
FROM golang:1.25-bookworm AS backend
WORKDIR /src
COPY backend/ ./
RUN go mod download && CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/commoncents ./cmd/commoncents
RUN GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.24.3
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend /out/ /usr/local/bin/
COPY --from=frontend /src/dist/ /app/web/
COPY backend/migrations/ /app/migrations/
USER 65532:65532
ENV STATIC_DIR=/app/web
EXPOSE 8080
CMD ["sh","-c","goose -dir /app/migrations postgres \"$DATABASE_URL\" up && exec commoncents"]
