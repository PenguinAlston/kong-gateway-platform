# Management API image.
FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/server ./cmd/server \
	&& CGO_ENABLED=0 GOOS=linux go build -o /bin/mcp-runtime ./cmd/mcp-runtime

FROM alpine:3.25.1
RUN apk upgrade --no-cache \
	&& apk add --no-cache ca-certificates \
	&& adduser -D -H -u 10001 appuser
COPY --from=build /bin/server /bin/server
COPY --from=build /bin/mcp-runtime /bin/mcp-runtime
USER appuser
EXPOSE 8080 8081
ENTRYPOINT ["/bin/server"]
