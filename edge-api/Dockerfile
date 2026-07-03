FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/edge-api .

FROM alpine:3.19
RUN adduser -D -u 10001 appuser
COPY --from=build /out/edge-api /usr/local/bin/edge-api
USER appuser
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/edge-api"]
