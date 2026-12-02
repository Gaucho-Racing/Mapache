FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src

# Each module replaces its siblings with relative paths, so the image builds
# without go.work and only needs the modules it depends on.
ENV GOWORK=off

COPY pkg/go.mod pkg/go.sum pkg/
COPY migrator/go.mod migrator/go.sum migrator/
COPY auth/go.mod auth/go.sum auth/
RUN cd auth && go mod download

COPY pkg/ pkg/
COPY auth/ auth/
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -C auth -trimpath -o /auth .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H auth
ENV TZ=UTC
USER auth

COPY --from=builder /auth /auth

EXPOSE 8080
ENTRYPOINT ["/auth"]
