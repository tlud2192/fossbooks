# syntax=docker/dockerfile:1
FROM golang:1.22-alpine AS build
WORKDIR /app

RUN apk add --no-cache git ca-certificates
COPY go.mod ./
# Copy source before tidy so go mod can resolve imports; tidy creates go.sum in build.
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /fossboooks-api ./cmd/api

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /fossboooks-api /usr/local/bin/fossboooks-api
EXPOSE 8080
CMD ["fossboooks-api"]
