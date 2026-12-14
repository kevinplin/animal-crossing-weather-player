# Animal Crossing Weather Player: a Go server with the web page built in.

# ---- build ----
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=docker
RUN CGO_ENABLED=0 go test ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/weather-player . \
 && mkdir -p /out/music /out/data

# ---- run ----
# scratch: just the program and the certificates it needs to reach open-meteo.com.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/weather-player /weather-player
# /music: the host's music folder (read-only). It exists even when nothing is
# mounted, so the app just sees an empty folder.
# /data: uploaded songs and the app's saved state (song hours, order, location).
COPY --from=build /out/music /music
COPY --from=build /out/data /data

ENV ADDR=:8080 MUSIC_DIR=/music DATA_DIR=/data
EXPOSE 8080
VOLUME /data

# Runs as root inside the container by default: NAS music folders are often
# readable only by their owner, and /music is mounted read-only, so the app
# can't change your music. To run as another user, set `user:` in
# docker-compose.yml and make sure it can read /music and write /data.
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD ["/weather-player", "-healthcheck"]

ENTRYPOINT ["/weather-player"]
