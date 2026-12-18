# Jobira

A UK marketplace for housekeepers and cleaners. Clients post jobs, professionals
and teams apply, and Jobira takes no commission on the work.

- `cmd/`, `internal/`, `migrations/`: the API (Go and PostgreSQL)
- `frontend/`: the website (React, built with Vite)

This guide puts the **waiting list** online: the API and database on Railway,
the website on Vercel. You deploy the whole platform once. Until launch day,
visitors can only see the waiting list, while admins and your team can use
everything. Launching later is one setting, not a new deployment.

- [Before you start](#before-you-start)
- [Part 1: Railway (database and API)](#part-1-railway-database-and-api)
- [Part 2: Vercel (website)](#part-2-vercel-website)
- [Part 3: Connect the domain](#part-3-connect-the-domain)
- [Part 4: Create the first admin](#part-4-create-the-first-admin)
- [Part 5: Lock it down](#part-5-lock-it-down)
- [Part 6: Check everything before sharing](#part-6-check-everything-before-sharing)
- [After it's live](#after-its-live)
- [If something goes wrong](#if-something-goes-wrong)
- [Run it on your own computer](#run-it-on-your-own-computer)

## Before you start

You need:

| What | Why |
|---|---|
| A Railway account on the **Pro** plan | Railway only lets Pro accounts send email over SMTP. On a smaller plan the waiting list works but no emails go out. |
| A Vercel account on the **Pro** plan | Vercel's free plan is for non-commercial sites only. |
| Access to this repository's GitHub account | Its owner has to allow Railway and Vercel to read the repository. |
| An email provider (Postmark, SendGrid, Amazon SES or similar) | It gives you the `SMTP_...` values below. Verify your domain with them first so emails don't land in spam. The API won't start without these values. |
| Access to the domain's DNS settings | To point `jobira.uk` and `api.jobira.uk` at the right place. |
| [Go](https://go.dev/dl/) and a copy of this repository on your computer | Only for creating the first admin in Part 4. |

Both services deploy the **`master`** branch here, so merge the work you want to
publish into `master` first.

The examples use `jobira.uk` for the website and `api.jobira.uk` for the
API. Swap in your own addresses if they differ.

## Part 1: Railway (database and API)

### 1. Create the project and database

1. In Railway, choose **New Project → Deploy PostgreSQL**.
2. Open the Postgres service, then **Settings**. Check the image version is
   **17 or later**, and set the region to one in Europe.
3. Turn on backups in the **Backups** tab.

### 2. Add the API

1. In the same project, choose **Create → GitHub Repo**.
2. If the repository isn't listed, choose **Configure GitHub App**, pick the
   GitHub account that owns it and give Railway access to this repository.
3. Select the repository. The first deployment may fail because it has no
   settings yet. That's expected.

### 3. Add the settings

Open the API service, go to **Variables → Raw Editor** and paste this, with your
own values:

```env
APP_ENV=production
LAUNCH_MODE=waitlist
TEAM_EMAILS=first@example.com,second@example.com

DATABASE_URL=${{Postgres.DATABASE_URL}}
JWT_SECRET=paste-a-long-random-value

FRONTEND_URL=https://jobira.uk
CORS_ALLOWED_ORIGINS=https://jobira.uk,https://www.jobira.uk

SMTP_HOST=from-your-email-provider
SMTP_PORT=587
SMTP_USERNAME=from-your-email-provider
SMTP_PASSWORD=from-your-email-provider
SMTP_FROM=hello@jobira.uk

TRUSTED_PROXIES=100.64.0.0/10
CLIENT_IP_HEADER=X-Real-IP
```

- `${{Postgres.DATABASE_URL}}` connects the API to the database. If you renamed
  the database service, use that name instead of `Postgres`.
- `TEAM_EMAILS` lists the people who may sign up and use the platform before
  launch. Everyone else is turned away.
- `TRUSTED_PROXIES` and `CLIENT_IP_HEADER` let the API tell visitors apart on
  Railway. Without them everyone shares one request limit, and a busy day would
  block real sign-ups.
- Every address in `CORS_ALLOWED_ORIGINS` must start with `https://`.
- Use `SMTP_PORT=587`. Port 465 doesn't work with this API.
- `SMTP_FROM` is the email address only, without a name in front.
- Stripe isn't needed until launch.

To make a `JWT_SECRET`, run one of these and paste the result. Keep it private,
and keep it the same at launch so people stay signed in. The API refuses to
start with one shorter than 32 characters.

```bash
# Mac, Linux or Git Bash
openssl rand -hex 32
```

```powershell
# Windows PowerShell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [BitConverter]::ToString($b) -replace '-'
```

### 4. Check the deploy settings

In the API service's **Settings**:

| Setting | Value |
|---|---|
| Source → Branch | `master` |
| Source → Root Directory | leave empty |
| Build → Builder | Dockerfile |
| Deploy → Pre-deploy Command | `/app/bin/jobira-migrate -direction up` |
| Deploy → Healthcheck Path | `/ready` |
| Region | the same one as the database |

The pre-deploy command sets up the database, and updates it on every later
deployment. If it fails, Railway keeps the old version running.

### 5. Deploy and test

1. Press **Deploy** and wait for the service to show as active.
2. In **Settings → Networking**, choose **Generate Domain**. If it asks for a
   port, use `8080`.
3. Open these in your browser, using the address Railway gives you:

| Address | You should see |
|---|---|
| `https://<railway-address>/ready` | `{"status":"ok"}` |
| `https://<railway-address>/launch` | `{"mode":"waitlist","full_access":false}` |

## Part 2: Vercel (website)

1. In Vercel, choose **Add New → Project** and import this repository. If it
   isn't listed, choose **Adjust GitHub App Permissions** and allow it.
2. Set **Root Directory** to `frontend`. This matters: the site won't build
   without it.
3. Vercel should detect **Vite**. Leave the build command (`npm run build`) and
   output folder (`dist`) as they are.
4. Under **Environment Variables**, add:

   | Name | Value |
   |---|---|
   | `VITE_API_URL` | the API address from Part 1, with no slash at the end |

5. Press **Deploy**.
6. Copy the site's `.vercel.app` address and add it to `CORS_ALLOWED_ORIGINS` on
   Railway (comma-separated), so you can test before the domain is connected.
   Railway redeploys the API when you save.
7. Open the `.vercel.app` address. You should land on the waiting list.

`VITE_API_URL` is built into the site. If you change it later, redeploy on
Vercel for it to take effect.

## Part 3: Connect the domain

**API**

1. In Railway, open the API service's **Settings → Networking → Custom Domain**
   and add `api.jobira.uk`.
2. Add the DNS records Railway shows you at your domain provider.
3. Wait until Railway shows the domain as connected, then open
   `https://api.jobira.uk/ready`.

**Website**

1. In Vercel, open **Settings → Domains** and add `jobira.uk` and
   `www.jobira.uk`.
2. Add the DNS records Vercel shows you.
3. In **Settings → Environment Variables**, change `VITE_API_URL` to
   `https://api.jobira.uk`.
4. Open **Deployments**, pick the latest one and choose **Redeploy**.

DNS changes usually work within minutes but can take up to a day or two.

## Part 4: Create the first admin

Admins can't sign up on the website. Create the first one from your computer:

1. In Railway, open the Postgres service's **Variables** and copy
   `DATABASE_PUBLIC_URL`. If it's missing, turn on public access under
   **Settings → Networking** first.
2. In a terminal inside the repository folder, run one of these with your own
   details:

```powershell
# Windows PowerShell
$env:DATABASE_URL = 'paste DATABASE_PUBLIC_URL here'
$env:ADMIN_PASSWORD = 'a long, unique password (12+ characters)'
go run ./cmd/promote-admin -create -email you@example.com -name "Your Name"
Remove-Item Env:DATABASE_URL, Env:ADMIN_PASSWORD
```

```bash
# Mac, Linux or Git Bash
DATABASE_URL='paste DATABASE_PUBLIC_URL here' ADMIN_PASSWORD='a long, unique password (12+ characters)' \
  go run ./cmd/promote-admin -create -email you@example.com -name "Your Name"
```

3. Sign in at `https://jobira.uk/login`.
4. Turn the database's public access off again in Railway.

This creates a **super admin**, who can do everything. Use an email address that
doesn't already have a Jobira account.

To let a few others check verification documents, sign in and go to
**Admin team → Add an admin**. They can only open the document checks, nothing
else.

## Part 5: Lock it down

The code can't do these for you. They take about ten minutes.

**Set spending limits**, so an attack or a mistake can't run up a bill:

| Where | What to set |
|---|---|
| Railway | **Workspace → Usage**: an email alert, and a hard limit. At the hard limit Railway stops your services, so leave some room. |
| Vercel | **Settings → Billing → Spend Management**: an amount, with notifications and the option to pause the site. |
| AWS (when you add file uploads) | **Billing → Budgets**: a monthly budget with email alerts. AWS budgets only warn; they don't stop spending. |
| Email provider | A monthly sending limit, if it has one. |

**Protect the accounts:**

- [ ] Two-factor sign-in is on for GitHub, Railway, Vercel, the email provider, the domain provider, AWS and Stripe.
- [ ] Only people who need it can open each one.
- [ ] On GitHub, **Settings → Code security** has Dependabot alerts and secret scanning on, where your plan offers them.
- [ ] The database's public access is off (Part 4, step 4).
- [ ] The API runs as **one** replica on Railway. Request limits are counted per copy.

## Part 6: Check everything before sharing

- [ ] `https://jobira.uk`, `/jobs` and `/pricing` all go to the waiting list.
- [ ] You can join the waiting list with a real email address.
- [ ] The welcome email arrives, and its referral link opens the waiting list.
- [ ] Signing up at `/register` with an email that isn't in `TEAM_EMAILS` is refused.
- [ ] The admin can sign in and sees the new entry under **Admin → Waitlist**.
- [ ] `http://jobira.uk` and `http://api.jobira.uk/ready` both switch to `https://`.
- [ ] `/privacy`, `/terms` and `/cookies` show no yellow "to be confirmed" notes. Fill those in
      `frontend/src/lib/legal.ts`, then redeploy on Vercel.

If all seven pass, share `https://jobira.uk/coming-soon`.

## After it's live

**Publishing changes.** Merge into `master`. Railway and Vercel redeploy by
themselves, and visitors still only see the waiting list.

**Downloading the list.** Go to **Admin → Waitlist → Export CSV**. Only email people
whose consent column says Yes.

**When someone asks to leave or to stop emails.** The policies tell people to
email `hello@jobira.uk`. Find them under **Admin → Waitlist** and choose
**Remove** or **Stop emails** on their row. If you also keep a copy of the list
in an email tool, remove or unsubscribe them there too.

**Adding a team member.** Add their email to `TEAM_EMAILS` on Railway. They can
then sign up at `/register`.

**Changing email provider.** Nothing in the code changes, and the waiting list
isn't affected:

1. Verify `jobira.uk` with the new provider by adding the DNS records it gives
   you. Keep the old provider's records for now. A domain can only have one SPF
   record, so if both need one, combine them.
2. Replace the `SMTP_...` values on Railway and let it redeploy.
3. Join the waiting list with a spare address and check the email arrives.
4. Remove the old provider's DNS records and close that account.

**Verification documents.** Uploading IDs needs a private Amazon S3 bucket. The
waiting list doesn't use it, but set it up before launch:

1. Create a private bucket in a UK or EU region with **versioning on**.
2. Allow uploads (`PUT`) from your website's address in the bucket's CORS
   settings.
3. Create an AWS user that may only use `s3:PutObject`, `s3:GetObject` and
   `s3:GetObjectVersion` on that bucket.
4. Add `AWS_REGION`, `KYC_S3_BUCKET`, `AWS_ACCESS_KEY_ID` and
   `AWS_SECRET_ACCESS_KEY` on Railway.

**Launch day.** Add the Stripe settings, then change `LAUNCH_MODE` to `live` on
Railway. The website opens by itself. Follow the launch steps in
[DEPLOYMENT.md](DEPLOYMENT.md#launch-day), because payments need setting up
first.

## If something goes wrong

| What you see | What to do |
|---|---|
| The API stops with `... is required in production` | That setting is missing on Railway. Add it and redeploy. |
| The healthcheck fails on `/ready` | The database isn't up to date. Check the pre-deploy command is set and read its log. |
| `403 Jobira isn't open yet` | Normal while `LAUNCH_MODE=waitlist`, unless you're an admin or in `TEAM_EMAILS`. |
| Joining the list fails, and the browser console mentions CORS | Add the exact website address to `CORS_ALLOWED_ORIGINS`, including `https://` and with no slash at the end. |
| The site still calls the old API address | Redeploy on Vercel after changing `VITE_API_URL`. |
| Refreshing a page on Vercel gives a 404 | Set the Root Directory to `frontend`, then redeploy. |
| Vercel blocks a deployment because of the commit author | For private repositories, that person needs to be a member of the Vercel team. |
| The API stops with `JWT_SECRET must be at least 32 characters` | Make a longer one as in Part 1, step 3. |
| The browser console mentions Content Security Policy | `VITE_API_URL` was wrong when the site was built. Fix it and redeploy on Vercel. |
| "Too many wrong passwords" | Wait 15 minutes. It pauses after 10 wrong tries. |
| No emails arrive | Check Railway is on Pro, then check the `SMTP_...` values and your provider's log. |
| `429 Too Many Requests` for ordinary visitors | Check `TRUSTED_PROXIES` and `CLIENT_IP_HEADER` are set as in Part 1. |

## Run it on your own computer

You need Go, Node.js 22 or later and PostgreSQL 17 or later.

1. Create an empty database called `jobira`.
2. Copy `.env.example` to `.env` and fill in `DATABASE_URL` and `JWT_SECRET`.
   Add `LAUNCH_MODE=waitlist` if you want to see the waiting list.
3. Start the API:

   ```bash
   go run ./cmd/migrate -direction up
   go run ./cmd/api
   ```

4. In a second terminal, start the website:

   ```bash
   cd frontend
   npm ci
   npm run dev
   ```

5. Open `http://localhost:5173`.

More detail: [DEPLOYMENT.md](DEPLOYMENT.md) covers how waitlist mode works and
launch day, and [migrations/README.md](migrations/README.md) covers the database.
