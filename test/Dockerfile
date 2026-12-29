# The Go test image for unit.sh: the backup tests need pg_dump and pg_restore
# as new as the server, which Alpine does not package yet.
FROM postgres:19-alpine AS postgres-client
FROM golang:1.23-alpine
RUN apk add --no-cache gcc musl-dev ffmpeg zstd-libs lz4-libs krb5-libs libldap openssl
COPY --from=postgres-client /usr/local/bin/pg_dump /usr/local/bin/pg_restore /usr/local/bin/
COPY --from=postgres-client /usr/local/lib/libpq.so.5 /usr/local/lib/
