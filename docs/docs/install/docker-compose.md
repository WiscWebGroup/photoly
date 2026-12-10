---
title: Docker Compose
sidebar_position: 1
---

Docker Compose is the supported way to run Photoly. For the shortest path, see the [Quick start](../overview/quick-start.md).

## Data

`photoly serve` migrates the schema on start. It also seeds settings and the administrator. A repeated start keeps records, passwords and settings.

| Data | Location |
| --- | --- |
| PostgreSQL | `postgres_data` volume |
| Media | `./upload_data` |
| Model weights | `photoly_models` volume |

:::danger
Never run `docker compose down -v` on a production deployment. It deletes the database volume.
:::

## Access from another machine

1. Open `http://<server-address>:5200`.
2. Set `PUBLIC_BASE_URL` to an API URL that users can reach. Example: `http://<server-address>:5200/api`.

The frontend uses a same-origin `/api` proxy. Browser API requests follow the address in the address bar. Share links copied in the web app follow its API address, including the current host and `/api` prefix. Legacy API clients that omit `shareBase` use `PUBLIC_BASE_URL`. A recipient must be able to reach that address.

## Reverse proxies and performance

The `web` container compresses text responses (the app's scripts and styles, and API JSON such as photo lists). Photos and videos are already compressed and are sent as they are. Browsers keep thumbnails and images in their cache; see [Media caching](../api.md#media-caching).

Browsers that accept Brotli get it: scripts and styles are compressed at build time at the highest level, and API responses as they are sent. The in-browser AI engine, for example, downloads as about 3.9 MB with Brotli instead of 6.8 MB with gzip. Browsers ask for Brotli only over HTTPS or on `localhost`, so plain HTTP on a LAN address (`http://<server-address>:5200`) uses gzip.

If you put another reverse proxy in front of Photoly, keep the `Cache-Control`, `ETag` and `Last-Modified` headers of `/api` responses as they are, and pass the browser's `Accept-Encoding` header through so the `web` container can choose Brotli. Serving over HTTPS with HTTP/2 also lets the browser fetch many thumbnails at once.

## AI

A new install starts with AI on, and AI search works for every account. By default each user's browser runs the models, so the browser downloads a model the first time it needs one. The server downloads a model only when you or a user choose server processing. To turn AI off, open **AI Management** and select **Pause AI**.

An upgrade does not turn AI on.

For details, see [AI management](../administration/ai-management.md).
