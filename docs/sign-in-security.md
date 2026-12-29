# Sign-in security

## First sign-in

A new install has no accounts. The setup wizard asks for the **setup token**, which the app writes to its log at
start-up:

```
docker compose logs app | grep "setup token"
```

It changes at each start until the first account exists; set `SETUP_TOKEN` in the app's environment to choose it.
The first account is the owner. With Jellyfin or Emby it must be an administrator of that server.

## New accounts

**Settings > Users > Enable New Sign-In** covers Plex, Jellyfin and Emby. When it is off, only accounts that already
exist can sign in.

## Behind a reverse proxy

- **Settings > General > Trusted Networks**: the proxy's addresses or CIDR ranges. The client address it reports in
  `X-Forwarded-For` is then used, so sign-in limits apply to each client separately. The header is ignored from any
  other address.
- Pass the `Host` header on, or set **Application URL** to the address you browse to. Changes are accepted only from
  one of the two.

## Other sites and applications

A request from a signed-in browser that changes something, or opens a WebSocket, must come from Castrarium itself.
Scripts should send the API key in `X-Api-Key`.
