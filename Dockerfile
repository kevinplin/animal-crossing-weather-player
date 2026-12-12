# Animal Crossing Weather Player: a static single-page app served by nginx.
FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY index.html /usr/share/nginx/html/index.html

# - Uploaded files (for example from a NAS) can arrive readable only by their owner.
#   Make them world-readable so nginx can serve them (avoids 403 Forbidden).
# - /music is where the host's music folder is mounted (read-only). It exists even
#   when nothing is mounted, so the app just sees an empty folder.
# - NAS music folders are often readable only by their owner, and a read-only mount
#   can't be chmod-ed. Run nginx's worker as root inside the container so it can
#   read them. The mount is read-only, so the container can't change your music.
RUN chmod 644 /etc/nginx/conf.d/default.conf /usr/share/nginx/html/index.html \
 && mkdir -p /music \
 && sed -i 's/^user[[:space:]].*;/user root;/' /etc/nginx/nginx.conf

EXPOSE 80

HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1/ || exit 1
