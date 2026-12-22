FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY ingest/go.mod ingest/go.sum ingest/
RUN cd ingest && go mod download

COPY pkg/ pkg/
COPY ingest/ ingest/
ARG TARGETOS
ARG TARGETARCH
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C ingest -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME" \
    -o /ingest .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H ingest
ENV TZ=UTC
USER ingest

COPY --from=builder /ingest /ingest

EXPOSE 8083
ENTRYPOINT ["/ingest"]
