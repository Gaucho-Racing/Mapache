FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS source

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY migrator/go.mod migrator/go.sum migrator/
COPY simulator/go.mod simulator/go.sum simulator/
COPY admin/go.mod admin/go.sum admin/
RUN cd admin && go mod download

COPY pkg/ pkg/
COPY migrator/ migrator/
COPY admin/ admin/
ARG TARGETOS
ARG TARGETARCH

FROM source AS dev-builder
COPY simulator/sim/ simulator/sim/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C admin -tags devsim -trimpath -o /admin .

FROM source AS builder
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
ARG VERSION=
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C admin -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME -X github.com/gaucho-racing/mapache/pkg/buildinfo.Version=$VERSION" \
    -o /admin .

FROM alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H admin
ENV TZ=UTC
USER admin

EXPOSE 8081
ENTRYPOINT ["/admin"]

FROM runtime AS dev
USER root
ENV XDG_CONFIG_HOME=/var/lib/mapache-admin
RUN mkdir -p "$XDG_CONFIG_HOME" && chown admin "$XDG_CONFIG_HOME"
USER admin
COPY --from=dev-builder /admin /admin

FROM runtime AS prod
COPY --from=builder /admin /admin
