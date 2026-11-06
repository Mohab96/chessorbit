# syntax=docker/dockerfile:1
# ChessOrbit backend image: static Go binaries + Stockfish for the worker.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/admin  ./cmd/admin

FROM debian:trixie-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends stockfish ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY migrations ./migrations
COPY testdata ./testdata
ENV STOCKFISH_PATH=/usr/games/stockfish
EXPOSE 8787
CMD ["/usr/local/bin/server"]
