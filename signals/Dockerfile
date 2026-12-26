FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY signals/go.mod signals/go.sum signals/
RUN cd signals && go mod download

COPY pkg/ pkg/
COPY signals/ signals/
ARG TARGETOS
ARG TARGETARCH
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C signals -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME" \
    -o /mapache-signals .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H signals
ENV TZ=UTC
USER signals

COPY --from=builder /mapache-signals /mapache-signals

EXPOSE 8086
ENTRYPOINT ["/mapache-signals"]
