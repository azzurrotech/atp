# atp — Azzurro Technology Ports
# Multi-stage build: stdlib-only Go binary on a minimal alpine runtime.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
ARG VERSION=1.0.0
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/atp .

FROM alpine:3.21
RUN addgroup -S atp && adduser -S atp -G atp
COPY --from=build /out/atp /usr/local/bin/atp
USER atp
ENV ATP_CONFIG=/config/atp.json
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s \
    CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/atp"]
CMD ["-config", "/config/atp.json"]