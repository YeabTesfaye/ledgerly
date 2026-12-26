# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/seed

# SEC: container-minimal
# Distroless: no shell, no package manager. Runs as an unprivileged user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/api /out/seed /
ENV APP_ENV=production HTTP_ADDR=:8088
USER nonroot:nonroot
EXPOSE 8088
HEALTHCHECK --interval=10s --timeout=4s --start-period=10s --retries=3 CMD ["/api", "healthcheck"]
ENTRYPOINT ["/api"]
