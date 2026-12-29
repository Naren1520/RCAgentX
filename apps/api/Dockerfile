# Build from the repository root:  docker build -f apps/api/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src

# Dependencies first, so they are cached until go.mod changes.
COPY go.mod go.sum ./
RUN go mod download

COPY packages ./packages
COPY apps/api ./apps/api
ARG RELEASE=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./apps/api/cmd/api

# No shell, no package manager, not root: only the binary and CA certificates.
FROM gcr.io/distroless/static-debian12:nonroot
ARG RELEASE=dev
ENV RELEASE=$RELEASE
COPY --from=build /out/api /api
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=4s --start-period=10s --retries=3 CMD ["/api", "healthcheck"]
ENTRYPOINT ["/api"]
