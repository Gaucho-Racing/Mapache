FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY sessions/go.mod sessions/go.sum sessions/
RUN cd sessions && go mod download

COPY pkg/ pkg/
COPY sessions/ sessions/
ARG TARGETOS
ARG TARGETARCH
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C sessions -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME" \
    -o /mapache-sessions .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H sessions
ENV TZ=UTC
USER sessions

COPY --from=builder /mapache-sessions /mapache-sessions

EXPOSE 8085
ENTRYPOINT ["/mapache-sessions"]
