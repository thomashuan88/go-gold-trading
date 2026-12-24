# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goldbot ./cmd/goldbot
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dashboard ./cmd/dashboard

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/goldbot /app/goldbot
COPY --from=build /out/dashboard /app/dashboard
ENV TZ=Asia/Kuala_Lumpur
ENV WEB_PORT=8011
USER 65532:65532
ENTRYPOINT ["/app/goldbot"]
