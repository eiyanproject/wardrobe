# The app: one Go binary with the pages inside, on Alpine.
FROM node:lts-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi
COPY web/ ./
RUN npm run build

FROM golang:alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY --from=web /src/internal/web/dist internal/web/dist
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT" -o /wardrobe ./cmd/wardrobe

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 wardrobe && mkdir /data && chown 10001 /data
COPY --from=build /wardrobe /usr/local/bin/wardrobe
# The version and the way to run it belong together; the box copies this out.
COPY deploy/compose.yaml /usr/share/wardrobe/compose.yaml
USER 10001
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["wardrobe", "health"]
ENTRYPOINT ["wardrobe"]
