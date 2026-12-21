# Leafen on Google Cloud's free server

On a cloud server, Leafen stays on while your computer is off and opens from
anywhere, but cloud servers usually cost money. Google Cloud gives every
billing account one small server that stays free all month. One line puts
Leafen on it, with a public `https` address on the internet that Tailscale
gives it. It takes about twenty minutes, most of it waiting. The server is
small: it suits one person or a few trying Leafen, and a team's everyday work
wants your own server or a VPS, where Leafen moves whole.

You need a Google account with a Google Cloud
[billing account](https://console.cloud.google.com/billing) (Google asks for a
card even for what is free) and a free [Tailscale](https://tailscale.com)
account, which gives your server its address. You can make the second on the
way.

## Do it yourself

1. Open [Google's Cloud Shell](https://shell.cloud.google.com/?show=terminal)
   and log in. It is a terminal in your browser; there is nothing to install.
2. Paste this line and press Enter. If Google asks to use your account, press
   **Authorize**. To read what it runs first, open
   [the script](https://leafen.org/google-free.sh) in your browser.

   ```sh
   curl -fsSL https://leafen.org/google-free.sh | bash
   ```

3. Choose where your Leafen will be opened from most.
4. Open the Tailscale link it shows, log in and press **Connect**. The
   terminal notices by itself.
5. Open the last link it shows and type your name. That's your Leafen.

Paste the same line again to update Leafen, or if something stopped on the
way: it carries on from there.

## Let your agent do it

If Google Cloud is new to you, or you get stuck, paste this to the AI agent
you use:

```text
Read https://github.com/leafen-org/leafen/blob/main/docs/google-cloud-free.md, put Leafen on Google Cloud's free server for me and take me through its setup.
```

## What is free, and what isn't

- Free each month: one `e2-micro` server in Oregon, Iowa or South Carolina,
  a 30 GB disk and 1 GB sent out to the internet. Opening Leafen for the first
  time on a device takes 3 to 5 MB of that.
- A second server of this kind in the same billing account is charged for. The
  line looks for one first and asks.
- Google charges for an IPv4 address, so the server has none. Some services
  Leafen reaches have no IPv6 — the files attached in Notion, Slack, GitHub,
  where Leafen's apps come from — so the line also turns on Cloudflare's free
  [WARP](https://one.one.one.one), which carries Leafen's requests out. Running
  the line agrees to Cloudflare's
  [terms for it](https://www.cloudflare.com/application/terms/). Should WARP
  not start, Leafen still runs, without those services.
- Tailscale's free plan is for personal use; a company needs a paid one.
- The server has 1 GB of memory: enough to try Leafen, alone or with a few
  people. With a small team's data Leafen used up to 787 MB
  ([measured](https://github.com/leafen-org/leafen/blob/main/docs/self-hosting.md#how-much-one-server-holds)), so a team's
  everyday work wants a bigger server.

Each limit, what counts toward it and how to stay at zero:
[What stays free, and its limits](google-cloud-free-limits.md).

To remove everything, delete the project it made. Its name is in the last
lines the command prints: `gcloud projects delete <project>`.

## For agents

Choose where to run it:

- **You can use the person's browser:** Cloud Shell, as above. The person
  presses **Authorize** themselves.
- **You have a terminal on their computer:** it needs
  [Google's `gcloud`](https://cloud.google.com/sdk/docs/install). The person
  logs in to it themselves (`gcloud auth login` opens their browser). It stays
  signed in there afterwards; `gcloud auth revoke --all` signs it out.

Ask the person first where Leafen will be opened from most, then run:

```sh
curl -fsSL https://leafen.org/google-free.sh | bash -s -- --region=oregon
```

| Option | When |
| --- | --- |
| `--region=oregon`, `iowa` or `south-carolina` | always: Asia, the Pacific and the western Americas; the central Americas; Europe, Africa and the eastern Americas |
| `--billing=<account id>` | they have several billing accounts: the line lists them, marking any that runs a free server already, and they choose |
| `--second` | they already run a free server and agree to pay for another |
| `--update` | Leafen is running and they want the newest one; it is away two or three minutes |

With no terminal to answer from, the line never waits for a person. It ends,
says what comes next, and goes on from there when you run it again:

| It ends with | What to do |
| --- | --- |
| `0` | Leafen is ready. Give the person the link it printed; they open it and type their name |
| `2` | An answer is missing. Ask the person, and add the option it names |
| `3` | It printed a Tailscale link for the person to open, or the server is still at work. Run the same line again once they have done it, or in a minute. If it shows the same link again after they pressed Connect, have them open that link once more |
| `1` | Something failed; Google's own words are above it |

The first run takes about five minutes before it ends: run it in the
background, or allow it ten. If it is cut off, run it again.

Logging in to Google and Tailscale and adding a card are the person's to do.
Running the line agrees to Cloudflare's WARP terms for them, so tell them
that before the first run. Never run `--second` or delete a project without
their yes. Once Leafen is ready, offer to connect yourself to it
([Installing Leafen, For agents](https://github.com/leafen-org/leafen/blob/main/docs/install.md#for-agents)).
