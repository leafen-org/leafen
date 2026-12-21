# Google Cloud's free server: what stays free, and its limits

Google Cloud's Always Free tier is not a trial: it has no end date. Within the
limits below, the server Leafen runs on costs nothing, month after month, for
as long as Google offers it. This page says what each limit is, what in Leafen counts toward it, and
where a cost could start. Google's own list is
[Free Tier features](https://cloud.google.com/free/docs/free-cloud-features#compute):
if it changes, that page is the one that counts.

## Free each month

| | Free each month | In Leafen |
| --- | --- | --- |
| The server | One `e2-micro` in Oregon (`us-west1`), Iowa (`us-central1`) or South Carolina (`us-east1`) | The [install line](google-cloud-free.md) makes one there. It has 1 GB of memory and a shared processor: enough to try Leafen, alone or with a few people. With a small team's data Leafen used up to 787 MB ([measured](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#how-much-one-server-holds)), so a team's everyday work wants a bigger server. |
| The disk | 30 GB of standard disk | The system and Leafen take a few GB of it. The rest holds your pages, messages and files. |
| Data sent out | 1 GB to the internet, to anywhere but China and Australia | Everything your devices and agents load from Leafen. Opening Leafen for the first time on a device takes 3 to 5 MB. Files and pictures opened on devices use the most. |
| Data coming in | Free, with no limit | Moving your Notion or Slack in, files you upload, Leafen's updates. |

## What costs money

- **A second free server.** One per billing account is free; another of the
  same kind is charged for. The install line looks for one first and asks.
- **Another region or a bigger server.** Only `e2-micro` in the three regions
  above is free.
- **An IPv4 address.** Google charges for one, so the server has none and
  reaches IPv4-only services through Cloudflare's free WARP
  ([why](google-cloud-free.md#what-is-free-and-what-isnt)).
- **Going over.** Data sent out beyond 1 GB in a month, or disk beyond 30 GB,
  is charged at Google's prices, for the part over the limit only.
- **Tailscale for a company.** Not Google: Tailscale's free plan is for
  personal use, and a company needs a paid one.

## Staying at zero

- **Set a budget alert.** In the Google Cloud console, Billing → Budgets &
  alerts → Create budget: a small amount, alerts at 50% and 100%. Google
  emails you when charges reach those points. An alert warns; it doesn't
  stop charges.
- **Look at the bill.** Billing → Reports shows each month's charges, by
  service. A month inside the limits shows 0.
- **Keep large files in mind.** Pages and messages are small. A team that
  opens large videos or many big files on its devices every day is what
  reaches 1 GB sent out.

## When you outgrow it

The free server is for trying Leafen. For a team's everyday work, move to
your own server or a VPS: Leafen moves whole,
with its people, pages, files and settings
([Moving to another server](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#moving-to-another-server)).
To remove the free server, delete the project the install line made
(`gcloud projects delete <project>`; its name is in the last lines the line
prints).
