# Publishing Secret Personas

One thing dictates every hosting choice: **all game state lives in the memory of
a single process.** No database. That means:

- Run exactly ONE instance. No autoscaling, no multiple replicas.
- A restart or redeploy wipes every in-progress game. Deploy before the session,
  not during it.
- Anything "serverless" / scale-to-zero will drop games when it sleeps.

WebSockets work over HTTPS with no code change: htmx-ws picks `wss://`
automatically from the page protocol.

## Option A — Same room / same office Wi-Fi (no hosting)

This is what the app was built for.

```bash
go build -o secret-personas .
./secret-personas
```

Find the laptop's LAN IP (`ip addr` / `ipconfig`), then everyone opens
`http://<laptop-ip>:8080`. Done. Nothing leaves the network.

## Option B — Remote colleagues, one-off session (free, ~1 minute)

Run it locally and expose it with a Cloudflare Quick Tunnel. No account, free,
gives an HTTPS URL, proxies WebSockets.

```bash
./secret-personas &                      # running on :8080
cloudflared tunnel --url http://localhost:8080
```

It prints a `https://random-name.trycloudflare.com` URL. Share that. The URL
lives only as long as `cloudflared` runs, and changes each time you restart it.
Fine for a workshop; not for a permanent link. (ngrok works the same way.)

Install cloudflared: https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/downloads/

## Option C — A persistent URL that stays up

You need a single always-on instance. A `Dockerfile` and `fly.toml` are included.

- **Fly.io** (`fly launch` then `fly deploy`). No free tier anymore; a single
  256 MB machine is roughly a couple of euros a month. The included `fly.toml`
  pins one machine and disables auto-stop on purpose. Verify current pricing
  yourself before you commit.
- **A small VPS** (e.g. Hetzner): cheapest predictable option. `scp` the binary
  or the Docker image, run it behind Caddy for automatic HTTPS:
  ```
  yourdomain.example {
      reverse_proxy localhost:8080
  }
  ```
  Caddy handles the certificate and the WebSocket upgrade transparently.
- **Render / Railway**: work, but the free/idle tiers sleep the app, which kills
  in-memory games and adds a cold start. Only acceptable if you wake it right
  before playing and accept that an idle gap ends the session.

Whatever you pick: one instance, no scaling, redeploy outside game time.
