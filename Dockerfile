FROM golang:1.23-alpine AS build
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o app-server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -o app-worker ./cmd/worker

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /app/app-server /app/app-server
COPY --from=build /app/app-worker /app/app-worker
EXPOSE 8080
ENTRYPOINT ["/app/app-server"]