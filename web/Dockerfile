FROM --platform=$BUILDPLATFORM node:22-alpine AS deps

WORKDIR /src

COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci

# Local development: docker compose mounts web/ over /src and kerbecs proxies
# to this server, so edits hot-reload without rebuilding the image.
FROM deps AS dev

EXPOSE 80
CMD ["npx", "vite", "--host", "0.0.0.0", "--port", "80", "--strictPort"]

FROM deps AS build

ARG VITE_GIT_SHA=unknown
ARG VITE_BUILD_TIME=unknown
ARG VITE_VERSION=
ARG VITE_MAPBOX_ACCESS_TOKEN=

COPY web/ ./
RUN npm run build

FROM nginx:1.29-alpine AS prod

COPY web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html

EXPOSE 80
