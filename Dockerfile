FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /openswitch ./cmd/openswitch

FROM alpine:3.20
WORKDIR /app
COPY --from=build /openswitch /app/openswitch
COPY configs/config.example.yaml /app/configs/config.yaml
EXPOSE 8080 5060/tcp 5060/udp
ENTRYPOINT ["/app/openswitch"]
CMD ["-config", "/app/configs/config.yaml"]
