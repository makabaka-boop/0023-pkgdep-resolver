# syntax=docker/dockerfile:1
# Multi-stage build supporting linux/arm64 and linux/amd64.
FROM golang:1.22-alpine AS build
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/pkgdep ./cmd/server

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/pkgdep /app/pkgdep
RUN mkdir -p /app/data
ENV PORT=8080
ENV DB_PATH=/app/data/app.db
EXPOSE 8080
ENTRYPOINT ["/app/pkgdep"]
