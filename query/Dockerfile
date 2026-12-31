FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY query/go.mod query/go.sum query/
RUN cd query && go mod download

COPY pkg/ pkg/
COPY query/ query/
ARG TARGETOS
ARG TARGETARCH
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C query -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME" \
    -o /mapache-query .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H query
ENV TZ=UTC
USER query

COPY --from=builder /mapache-query /mapache-query

EXPOSE 8087
ENTRYPOINT ["/mapache-query"]
