# Stage 1: build a static binary with the full Go toolchain.
FROM golang:1.24 AS build
WORKDIR /src
# Copy go.mod/go.sum first: this layer (the dependency download) is cached
# until they change, so code-only edits rebuild in seconds.
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
# CGO_ENABLED=0: no C library needed, so the binary runs on an empty image.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /lab ./cmd/lab

# Stage 2: ship only the binary. distroless/static has CA certs and a
# non-root user, and no shell or package manager for an attacker to use.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /lab /lab
EXPOSE 8080
ENTRYPOINT ["/lab"]
