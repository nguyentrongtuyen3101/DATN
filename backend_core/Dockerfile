# Build: binary Go tĩnh, image chạy chỉ chứa binary (~20 MB)
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22
# ca-certificates: gọi HTTPS tới Entra / Graph; tzdata: log theo giờ VN; wget: healthcheck
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=build /out/server ./server
EXPOSE 8080
CMD ["./server"]
