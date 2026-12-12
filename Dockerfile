FROM oven/bun:1.4.2-alpine AS web
WORKDIR /web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
RUN bun --bun run build

FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /build/bridge .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /build/bridge /usr/local/bin/bridge
COPY --from=web /web/dist /app/widget
ENV WIDGET_DIST_DIR=/app/widget
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/bridge"]
