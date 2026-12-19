# syntax=docker/dockerfile:1

# ---- build stage ----
FROM golang:1.26 AS builder
WORKDIR /src

# Cache dependencies first.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
RUN CGO_ENABLED=0 go build \
	-trimpath \
	-ldflags "-s -w \
	-X github.com/hillfolk/asciicat/cmd.version=${VERSION} \
	-X github.com/hillfolk/asciicat/cmd.commit=${COMMIT} \
	-X github.com/hillfolk/asciicat/cmd.date=${DATE}" \
	-o /out/asciicat .

# ---- runtime stage ----
# distroless static + nonroot: no shell, no package manager, runs as UID 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/asciicat /usr/local/bin/asciicat
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/asciicat"]
