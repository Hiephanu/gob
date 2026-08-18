# Multi-service build. Each compose service builds the same Dockerfile with
# `SERVICE` set to one of: job-api, job-scheduler, job-worker.
FROM golang:1.26-alpine AS build

ARG SERVICE=job-api
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/app ./cmd/${SERVICE}

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/app /usr/local/bin/app
COPY configs /app/configs
WORKDIR /app
ENTRYPOINT ["/usr/local/bin/app"]
