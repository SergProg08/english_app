FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /out/core ./cmd

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/core /usr/local/bin/core
COPY deployments ./deployments
COPY migrations ./migrations
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["core"]
CMD ["-config", "deployments/local.yaml"]
