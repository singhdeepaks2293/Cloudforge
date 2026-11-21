# syntax=docker/dockerfile:1

FROM rust:1.100-slim AS build

RUN apt-get update \
    && apt-get install -y --no-install-recommends protobuf-compiler ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY rust-network-engine ./rust-network-engine
COPY proto ./proto

WORKDIR /src/rust-network-engine
RUN cargo build --release -p cloudforge-grpc-server

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates netcat-openbsd \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /src/rust-network-engine/target/release/cloudforge-grpc-server /usr/local/bin/cloudforge-grpc-server

EXPOSE 50051
ENTRYPOINT ["/usr/local/bin/cloudforge-grpc-server"]
