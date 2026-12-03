FROM golang:1.27.4-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 go build -o /mijia_exporter .

FROM alpine:3.24
WORKDIR /app
COPY --from=build /mijia_exporter /usr/local/bin/mijia_exporter
COPY config.yml ./
ENTRYPOINT ["/usr/local/bin/mijia_exporter"]
