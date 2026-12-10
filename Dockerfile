FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /build/bridge .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /build/bridge /usr/local/bin/bridge
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/bridge"]
