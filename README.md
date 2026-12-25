# QOwnNotes Web App

[Online](https://app.qownnotes.org/) |
[QOwnNotes](https://www.qownnotes.org "QOwnNotes Official Site") |
[Documentation](https://www.qownnotes.org/getting-started/web-app.html) |
[Docker image](https://hub.docker.com/repository/docker/pbeke/qownnotes-web-app) |
[Changelog](CHANGELOG.md)

[![Build](https://github.com/qownnotes/web-app/actions/workflows/build.yml/badge.svg)](https://github.com/qownnotes/web-app/actions/workflows/build.yml)

With the QOwnNotes Web App you are able to take photos from your smartphone and insert it into your current note in
[QOwnNotes](https://www.qownnotes.org "QOwnNotes Official Site").

## Screenshot

![Screenshot](screenshot.png)

## Build and run

```shell
just term
```

Open <http://localhost:5173/> for the Vite development server. It proxies `/ws`
to the relay at `localhost:8080`.

## Docker Compose

You can use this `docker-compose.yml` example to run a container with the docker image:

```yml
version: "3.1"

services:
  web-app:
    image: pbeke/qownnotes-web-app
    ports:
      - "8080:8080"
```

### Public deployments

Put the app behind an HTTPS reverse proxy that supports WebSocket upgrades and
preserves the original `Host` header. Keep the Go listener private and use `wss://`
in QOwnNotes desktop; plain `ws://` is for loopback development.

The browser uses `/ws`. QOwnNotes desktop still uses `/ws/<token>` for compatibility
with existing relays.
Configure proxies and error monitoring to omit request paths for `/ws` and `/ws/*`.
Replace any pairing token that may already be present in retained logs, using the
desktop app's **Generate token** button. Anyone with a room token can join and
receive transfers as a desktop peer; share it only with devices you trust.
Update QOwnNotes desktop to get the incoming clipboard confirmation prompt.
