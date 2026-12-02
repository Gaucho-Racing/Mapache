FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY migrator/go.mod migrator/go.sum migrator/
RUN cd migrator && go mod download

COPY pkg/ pkg/
COPY migrator/ migrator/
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C migrator -trimpath -o /migrator .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H migrator
ENV TZ=UTC
USER migrator

COPY --from=builder /migrator /migrator

ENTRYPOINT ["/migrator"]
