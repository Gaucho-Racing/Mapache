FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY transcoder/go.mod transcoder/go.sum transcoder/
RUN cd transcoder && go mod download

COPY pkg/ pkg/
COPY transcoder/ transcoder/
ARG TARGETOS
ARG TARGETARCH
ARG GIT_SHA=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C transcoder -trimpath \
    -ldflags "-X github.com/gaucho-racing/mapache/pkg/buildinfo.Commit=$GIT_SHA -X github.com/gaucho-racing/mapache/pkg/buildinfo.BuiltAt=$BUILD_TIME" \
    -o /mapache-transcoder .

# Alpine 3.23 has ffmpeg 8, whose muxer keeps the frame timing renditions rely
# on, built with zimg for tone mapping HDR footage. Intel's media driver lets
# it encode on the GPU, and only exists for x86.
FROM alpine:3.23

RUN apk add --no-cache ca-certificates tzdata ffmpeg \
    && if [ "$(apk --print-arch)" = "x86_64" ]; then apk add --no-cache intel-media-driver; fi \
    && adduser -D -H transcoder
ENV TZ=UTC
USER transcoder

COPY --from=builder /mapache-transcoder /mapache-transcoder

EXPOSE 8087
ENTRYPOINT ["/mapache-transcoder"]
