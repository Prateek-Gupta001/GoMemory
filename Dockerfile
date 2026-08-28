FROM golang:1.25.3-alpine AS builder

WORKDIR /build

# 1. Copy only module files first to cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# 2. Copy the rest of the source code
COPY . .

# 3. Output the binary inside the working directory
RUN CGO_ENABLED=0 GOOS=linux go build -o userapi ./main.go

# 4. Use the static distroless image for CGO_ENABLED=0
FROM gcr.io/distroless/static-debian12

WORKDIR /app
COPY --from=builder /build/userapi ./userapi

ENTRYPOINT ["/app/userapi"]