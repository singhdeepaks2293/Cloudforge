# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/cloudforge-api ./cmd/api

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S cloudforge \
    && adduser -S -G cloudforge -h /home/cloudforge cloudforge

COPY --from=build /out/cloudforge-api /usr/local/bin/cloudforge-api

USER cloudforge
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cloudforge-api"]
