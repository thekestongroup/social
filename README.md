# Keston Social

Chats and servers, a feed, videos and Shorts, for organisations and personal accounts: https://social.keston.co. A Vue app (repo root, built with Keston UI) and a Go server (`api/`), served from one container. People sign in with Keston ID.

## Running it

```bash
pnpm install
pnpm build
cd api && KESTON_ID_URL=http://localhost:8080 KESTON_SOCIAL_DATABASE_URL=postgres://… KESTON_SOCIAL_WEB_DIR=../dist go run ./cmd/keston-social
```

Settings come from environment variables (`api/internal/config`): `KESTON_SOCIAL_CLIENT_SECRET` declares Social's settings to Keston ID (organisations set them in Keston Admin), `KESTON_SOCIAL_GIPHY_KEY` turns on GIFs, and `KESTON_SOCIAL_MEDIA` is where uploads go (`azure://<account>/<container>`, or a folder). Uploaded videos are processed into an HLS ladder with ffmpeg (`api/internal/worker`): `serve` does it too unless `KESTON_SOCIAL_WORKER=off`, in which case run `keston-social worker` separately (with `--until-empty` it stops when no videos are waiting, for a job that's started when there's work: `KESTON_SOCIAL_WORKER_JOB` is that Azure Container Apps job's resource ID, and `serve` starts it whenever a video finishes uploading); `KESTON_SOCIAL_X264_PRESET` sets the encoder speed (default `slow`). `KESTON_SOCIAL_DATABASE_MAX_CONNS` is how many database connections each copy may open (default 10, at least 2; `serve` keeps one for live updates). `KESTON_UI_SRC` builds against a Keston UI checkout before it's released.

All the text is in `src/locales/en.json`, and the server's errors carry a `key` the app shows from there.

## Deploying

Actions → Deploy (owner only, from `main`): builds the image, pushes it to ACR and updates the `keston-social` Container App. The infrastructure is in the `infra` repo.

## Licence

Source-available under the [PolyForm Noncommercial License 1.0.0](LICENSE): free to use, modify and share for any noncommercial purpose. Required notice: Copyright The Keston Group (https://github.com/thekestongroup).

Please report security issues privately; see [SECURITY.md](SECURITY.md).
