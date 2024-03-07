FROM golang:alpine AS builder

ENV GO111MODULE=on \
    GOPROXY=https://goproxy.cn \
    CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=arm
RUN apk add --no-cache git
WORKDIR /go/src/app
COPY . .
RUN go mod tidy
RUN go build -o /go/bin/app/sbus -v ./cmd

#final stage
FROM alpine:latest
RUN mkdir sqldb
COPY --from=builder /go/src/app/lua /app
COPY --from=builder /go/src/app/config.toml /app
COPY --from=builder /go/bin/app /app
WORKDIR /app
ENTRYPOINT [ "./sbus"]
LABEL Name=sbus Version=0.0.1
EXPOSE 9999