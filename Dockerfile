# ---------- этап сборки ----------
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /notes-server .

# ---------- рантайм ----------
FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=build /notes-server .
ENV APP_NAME="My Notes" \
    DATA_DIR=/app/data
RUN mkdir -p /app/data && chown -R appuser /app
USER appuser
EXPOSE 8000
VOLUME ["/app/data"]
CMD ["/app/notes-server"]
