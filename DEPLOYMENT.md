# Deploying Jobira

For step-by-step Railway and Vercel instructions, start with
[README.md](README.md). This page explains how it works and covers launch day.

Jobira runs as three parts: a PostgreSQL database, the Go API and the React
frontend. Before launch, the same deployment runs in **waitlist mode**:
visitors can only join the waitlist, while admins and the team can use the
whole platform. Launch day is a settings change, not a new deployment.

## How waitlist mode works

One switch on the API, `LAUNCH_MODE=waitlist`:

| Who | What they can use |
|---|---|
| Visitors | `/coming-soon` (the waitlist), `/login` and `/register`. Every other page sends them to `/coming-soon`. |
| Visitors, via the API | `GET /health`, `GET /ready`, `GET /launch`, `POST /waitlist`, `GET /waitlist/{code}`, `POST /auth/login`. Everything else returns `403 Jobira isn't open yet`. Sign-up is refused. |
| Team (`TEAM_EMAILS`) | Can sign up with a listed email, then use everything. |
| Admins | Everything, including **Admin → Waitlist** (sign-ups, referrals, top areas and services, CSV export). |

The frontend has no switch of its own: it asks `GET /launch` and follows the
API. If the API can't be reached it shows the waitlist, never the
unfinished pages.

Everything is stored in the production database from day one, so the
waitlist, admin accounts and team accounts carry straight into launch.

## 1. Database

Use a managed **PostgreSQL 17 or later** in a UK region (Neon, Supabase,
Render, Railway or Amazon RDS all work). Turn on daily backups.

On Railway, the pre-deploy command in the README runs the migrations for you.
Elsewhere, run every migration from your machine (the unused tables simply stay
empty until launch):

```bash
DATABASE_URL='postgres://...?sslmode=require' go run ./cmd/migrate -direction up
```

Check it reports version 86 with no errors. See `migrations/README.md`.

## 2. API

The repository includes a `Dockerfile` and `railway.json`, so Railway builds
and runs the API as is. It waits for `/ready`, which only passes once the
database is on the latest migration, so **run the migrations before
deploying**.

Any other host that builds Go works too (Render, Railway, Fly.io, a VM). Build with
`go build -o jobira-api ./cmd/api` and run `./jobira-api`; it listens on
`PORT` (default 8080).

Settings for waitlist mode:

| Setting | Value |
|---|---|
| `APP_ENV` | `production` |
| `LAUNCH_MODE` | `waitlist` |
| `TEAM_EMAILS` | `you@jobira.co.uk,dev@jobira.co.uk` (comma-separated) |
| `DATABASE_URL` | from your database host |
| `JWT_SECRET` | at least 32 random characters, or the API will not start (e.g. `openssl rand -hex 32`); keep it the same at launch so sign-ins survive |
| `CORS_ALLOWED_ORIGINS` | extra frontend addresses, comma-separated, each starting with `https://`. `https://jobira.co.uk`, `https://www.jobira.co.uk` and the Vercel preview are always allowed. `JOBIRA_CORS_ORIGINS` works the same way |
| `FRONTEND_URL` | the same address; used for referral links in emails |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` | your email provider (Postmark, SendGrid, Amazon SES) on your own domain with SPF, DKIM and DMARC |
| `TRUSTED_PROXIES` | your host's load balancer range, if it has one. On Railway: `100.64.0.0/10` |
| `CLIENT_IP_HEADER` | only if the load balancer doesn't use `X-Forwarded-For`. On Railway: `X-Real-IP` |

Stripe settings aren't needed while `LAUNCH_MODE=waitlist`.

Check `https://api.your-domain/health` returns `{"status":"ok"}` and
`/launch` returns `{"mode":"waitlist","full_access":false}`.

## 3. Frontend

Deploy `frontend/` to Vercel (already configured by `frontend/vercel.json`)
or any static host that serves `index.html` for every path.

| Setting | Value |
|---|---|
| `VITE_API_URL` | the API address, e.g. `https://api.jobira.co.uk` |

Build command `npm run build`, output folder `dist`.

## 4. First admin

Registration never creates admins, and the database won't turn an existing
account into one. Create the admin directly, from your machine, against the
production database:

```bash
DATABASE_URL='postgres://...' ADMIN_PASSWORD='12 or more characters' \
  go run ./cmd/promote-admin -create -email you@jobira.co.uk -name "Your Name"
```

Then sign in at `/login`. This is a super admin, who sees everything, including
Admin → Waitlist. To let a few others check verification documents and nothing
else, use **Admin → Admin team**.

## 5. Team members

Add their emails to `TEAM_EMAILS` on the API (and restart it). They sign up
at `/register` with that email and can then use the whole platform. Anyone
else who tries to sign up is turned away.

## 6. Check before sharing the link

1. As a visitor, open `/`, `/jobs` and `/pricing`: each should go to
   `/coming-soon`.
2. Join the waitlist with a real email: the welcome email should arrive with
   a referral link.
3. Sign in as the admin: Admin → Waitlist shows the sign-up.
4. Share `https://your-domain/coming-soon`.

## Building while the waitlist is live

Keep deploying as usual: visitors never see unfinished pages. For everyday
testing, use a **staging** copy (same code, `LAUNCH_MODE` unset, its own test
database, e.g. a Vercel preview plus a second API service), so real waitlist
data is never touched. Use team access on production for final checks only.

## Launch day

1. Add the Stripe settings (`STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`,
   `STRIPE_SUCCESS_URL`, `STRIPE_CANCEL_URL`, `STRIPE_PORTAL_RETURN_URL`,
   `STRIPE_PRICE_IDS`) and register the Stripe webhook.
2. Remove `LAUNCH_MODE` (or set it to `live`) and restart the API.
3. The frontend opens up on its own; nothing to redeploy there.
4. Email the waitlist. Admin → Waitlist shows who has since registered.

To close the platform again, set `LAUNCH_MODE=waitlist` and restart the API.
