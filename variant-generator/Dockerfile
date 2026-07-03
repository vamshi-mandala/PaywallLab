FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -o /out/variant-generator .

FROM alpine:3.19
RUN adduser -D -u 10001 appuser
COPY --from=build /out/variant-generator /usr/local/bin/variant-generator
USER appuser
EXPOSE 8091
ENTRYPOINT ["/usr/local/bin/variant-generator"]
