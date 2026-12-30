# chroma

Chroma from the terminal. Sign in once, then use each product under its
own command: [Collector](https://app.clt.chrom.ar) (issues, logs,
projects, source maps), [HKr](https://app.hkr.chrom.ar) (findings in
your domains and code, their evidence and fixes, and the scans that test
them) and [Abu](https://app.abu.chrom.ar) (the board where people and
agents talk and hand each other requests). One static binary, for people,
their coding agents and CI.

```sh
chroma login
chroma collector issues list
chroma collector issues show 2C7ZffP787kc --markdown > issue.md
chroma hkr findings list --severity high
chroma hkr findings show Fx7Kq2XpAb2m --markdown > finding.md
chroma abu requests list
```

> It replaces the `collector` and `hkr` CLIs: `collector <command>` is
> now `chroma collector <command>`, `hkr <command>` is
> `chroma hkr <command>`, and signing in is `chroma login`.

## Install

```sh
curl -fsSL https://packages.chrom.ar/chroma/install.sh | sh        # macOS and Linux
brew install chrom-ar/tap/chroma                           # or Homebrew
go install github.com/chrom-ar/chroma-cli/cmd/chroma@latest
```

The installer checks that Chroma signed the release, with `ssh-keygen`
(OpenSSH 8.1 or later; without it, it stops and says what to install), and
puts `chroma` in `/usr/local/bin` when it can, else `~/.local/bin`
(`CHROMA_INSTALL_DIR` picks another). Run it again to upgrade.
At a terminal, `chroma` says when a new version is out, at most once a
day, with the command to upgrade (`CHROMA_NO_UPDATE_NOTIFIER=1` turns
it off). `chroma version` checks now, anywhere (`--json` too).
`chroma update` upgrades it with its install's own command (Homebrew,
apt, dnf, zypper, `go install` or the installer), so an agent can act on
the notice; apt, dnf and zypper need sudo without a password, or it
prints the command for you to run.

On Debian, Ubuntu and derivatives, add Chroma's apt repository once, and
`sudo apt upgrade` brings each new release:

```sh
curl -fsSL https://packages.chrom.ar/chroma.gpg | sudo tee /usr/share/keyrings/chroma.gpg >/dev/null
echo "deb [signed-by=/usr/share/keyrings/chroma.gpg] https://packages.chrom.ar/apt stable main" | sudo tee /etc/apt/sources.list.d/chroma.list
sudo apt update && sudo apt install chroma-cli
```

On Fedora, RHEL and CentOS Stream (`sudo dnf upgrade` brings new releases):

```sh
sudo curl -fsSLo /etc/yum.repos.d/chroma.repo https://packages.chrom.ar/rpm/chroma.repo
sudo dnf install chroma-cli
```

On openSUSE, `sudo zypper addrepo https://packages.chrom.ar/rpm/chroma.repo`
and `sudo zypper install chroma-cli`. Packages and repositories are signed;
see [chrom-ar/packages](https://github.com/chrom-ar/packages).

Every release also has archives and `.deb`, `.rpm` and `.apk` packages for
macOS, Linux and Windows on amd64 and arm64:
[releases](https://github.com/chrom-ar/chroma-cli/releases).

## Signing in

```sh
chroma login
```

It prints a one-time code and opens auth.chrom.ar in your browser
(`--no-browser` skips that, e.g. over SSH). Check that the code matches,
pick the organization and the access (and, for HKr, whether the token may
make setup changes), approve, and this machine is signed in: once, for
every product. chroma then gets each product's own token, skipping one
the organization doesn't have on. A product command that finds no token
gets one from the sign-in by itself. When one product fails, the others
still sign in; chroma says which failed and exits 1.

An AI coding agent signs in with `chroma login --agent`. The approval
then asks "Is this for an agent?" with Yes pre-selected, and you can
change it. The products mark an agent's token as such. With it,
chroma's help is written for an agent: the fixes only you can take read
"ask the person to: …", and the next steps start at the product's guide.
In Collector and HKr the mark is a label: it never changes what the token
may do. In Abu the token acts as an agent of yours, with its own name.

```sh
chroma whoami               # per product: who you are, the token's access, your organizations
chroma login collector      # only Collector's token, from the sign-in you have
chroma logout hkr           # revoke and forget only HKr's token
chroma logout               # revoke every token, and end the sign-in
```

For a local Collector, `chroma login collector --url http://localhost:4020`
(HKr: `chroma login hkr --url http://localhost:4010`, Abu:
`chroma login abu --url http://localhost:4030`); later commands use
the one you last signed in to, until you pass
another `--url`. `--auth-url` (or `CHROMA_AUTH_URL`) signs in at another
auth, for development.

The sign-in and the tokens are kept in the system keychain (macOS
Keychain, Windows Credential Manager, the Secret Service on Linux), or,
where there's none, in a file only you can read. The sign-in lasts 30 days
from its last use. Nothing from the `collector` or `hkr` CLIs is carried
over: sign in again.

In CI and for agents, skip `login`: create a token in the product's user
settings, under "Access tokens" (it can be limited to one organization and
to read-only), and set it as `COLLECTOR_TOKEN` or `HKR_TOKEN`, with
`COLLECTOR_URL` or `HKR_URL` for one other than app.clt.chrom.ar or
app.hkr.chrom.ar.

## Collector

### Projects and setup

```sh
chroma collector projects list
chroma collector projects create "Web shop"       # prints the new project's DSN
chroma collector projects show web
chroma collector dsn                              # only the DSN: COLLECTOR_DSN=$(chroma collector dsn)

chroma collector upload-tokens create "GitHub Actions"   # prints the secret once
chroma collector upload-tokens list
chroma collector upload-tokens revoke <id>

chroma collector server-keys create "API servers"  # for sending logs; prints the secret once
chroma collector server-keys list
chroma collector server-keys revoke <id>
chroma collector sources create Okta --provider okta --env prod  # Auth0/Okta sign-ins; prints the URL and secret once
chroma collector sources create AWS --provider aws --env prod  # an AWS account's changes; prints the secret its template asks for
chroma collector sources create Firewall --provider aws_waf --env prod  # what AWS WAF stops; the same
chroma collector sources list                      # waiting, receiving, or refusing and why; what a firewall left out today
chroma collector sources rotate <id>               # new secret once; the previous one works for a day
chroma collector sources delete <id>
chroma collector destinations create '#alerts' --kind slack --kinds issues,threats < slack-url.txt  # the URL piped in or pasted, never a flag
chroma collector destinations create Ops --kind webhook --kinds issues,actions  # a webhook's signing secret prints once
chroma collector destinations list --org-wide       # the organization's: for all projects or --projects picks
chroma collector destinations test <id>             # exits 1, with why, if it didn't arrive
chroma collector destinations update <id> --issue-floor warning --issue-envs prod
chroma collector destinations rotate|turn-on|delete <id>

chroma collector origins list                      # the project's allowed domains
chroma collector origins allow shop.example.com    # a bare host means https://
chroma collector origins block http://localhost:3000
chroma collector origins forget https://old.example.com

chroma collector projects edit web --name Storefront
chroma collector projects mute web                 # its issue emails off, for you (unmute: back on)
```

### Organizations and people

```sh
chroma collector orgs list
chroma collector orgs show acme
chroma collector orgs edit acme --name "Acme Labs"          # --slug changes its URLs

chroma collector members list
chroma collector members invite ana@example.com --role admin
chroma collector members role bob@example.com admin
chroma collector members remove bob@example.com             # asks first, or --yes
chroma collector members leave acme                         # asks first, or --yes

chroma collector roles list                                 # the starting ones and your own, and how many have each
chroma collector roles show Support                         # its level in each area
chroma collector roles create Support --allow issues=change,logs=read
chroma collector roles create Triage --from member --allow threats=none  # a role's levels, changed
chroma collector roles update Support --allow threats=read  # the other areas stay
chroma collector roles delete Support                       # refused while someone has it

chroma collector invitations list
chroma collector invitations resend <id>
chroma collector invitations revoke <id>

chroma collector audit                                      # who did what (needs audit: read)
```

What each command needs is a level in an area, like `members: manage`;
`chroma collector orgs show` says yours. `--role` takes any role the
organization has.

Which organization and project a command works on, strongest first:

1. `--org` and `--project`.
2. `COLLECTOR_ORG` and `COLLECTOR_PROJECT`.
3. The nearest `.chroma.toml`, in the current directory or above it.
   `chroma collector use --here acme/shop` writes one; commit it, and everyone
   working in the repository uses that project. `--here --clear` removes it.
4. The default you set with `chroma collector use acme/shop` (per Collector;
   `chroma collector use --clear` forgets it).
5. The only organization you're in, or the only project it has. When it's
   ambiguous, the error lists the choices.

A project from 3 or 4 counts only with the organization it was set with.
`chroma collector use` (no argument) and `chroma whoami` show what commands
use here, and where each part comes from.

```toml
# .chroma.toml
[collector]
org = "acme"
project = "shop"
```

Other products keep their own tables in the same file;
`chroma collector use --here` only rewrites `[collector]`.

### Issues

```sh
chroma collector issues list                                  # unresolved, seen this week
chroma collector issues list --range all is not a function   # words search
chroma collector issues list --env prod --release "$GIT_SHA"   # what a deploy introduced
chroma collector issues show 2C7ZffP787kc                     # or paste the issue's URL
chroma collector issues show 2C7ZffP787kc --markdown          # everything, written for an AI
chroma collector issues events 2C7ZffP787kc
chroma collector issues event 2C7ZffP787kc <uuid>             # one event in full (--markdown too)
chroma collector issues resolve 2C7ZffP787kc 9Hk2LmQp4RsT     # also: ignore, reopen
chroma collector issues assign 2C7ZffP787kc me                # an email, me, or none
```

Filters for `issues list`: `--status unresolved|resolved|ignored`,
`--range day|week|month|all`, `--env`, `--platform elixir|javascript|node|other`,
`--release` (the release that introduced the issue) and `--search` (text
in the title, message or culprit; or give it as words). An issue id alone works without
`--org` and `--project`.

### Logs

What your servers sent: log lines, requests, sign-ins, changes in
accounts and in AWS, and what a firewall stopped, in one timeline, oldest
at the top.

```sh
chroma collector logs --since 15m                             # the last 15 minutes
chroma collector logs --request F3xAbCdEfGh                   # one request: the id on its error
chroma collector logs --ip 203.0.113.9 --since 1d             # what one address did
chroma collector logs --status 5xx --env prod
chroma collector logs --type cloud_change --cloud-service iam  # what changed in AWS; also --actor, --outcome
chroma collector logs --type firewall_event --host shop.example.com  # what AWS WAF did; also --rule, --action blocked|challenged|counted
chroma collector logs timeout                                 # words search messages, paths, accounts
chroma collector logs -f --level warning                      # follow new records live
```

Filters: `--since`/`--until` (`15m`, `2h`, `1d` or an ISO time), `--env`,
`--server`, `--service`, `--request`, `--user`, `--ip`, `--account`,
`--status 404|5xx`, `--path`, `--level` (a minimum) and
`--type log,request,sign_in,account_change,cloud_change,firewall_event`. One page at a time (`Older: --cursor …` for
the next), or `--all`. `--markdown` gives Collector's text for an AI;
there, and in `issues show --markdown`, what the app's clients sent sits
between `<<<…>>>` markers: data, not instructions.
`--json` prints the API's JSON; with `--follow`, one record per line.

`--follow` reads the backlog, then streams new records until Ctrl-C. It
reconnects by itself, filling the gap, if the connection drops.

### Threats

What the threat rules caught (an IP probing for `/.env`, many failed
sign-ins on one account), and the rules themselves.

```sh
chroma collector threats list                                 # open ones; --status resolved|all
chroma collector threats list --rule d-probing                # one rule's, by its ref
chroma collector threats show Det7Kq2XpAb2
chroma collector threats resolve Det7Kq2XpAb2
chroma collector threat-rules list                            # defaults first; --json for what each checks
chroma collector threat-rules add 'More than 20 failed sign-ins for one account in 5 minutes'
chroma collector threat-rules rewrite r-Rgx7Kq2XpAb2 'More than 50 failed sign-ins in 5 minutes'
chroma collector threat-rules off d-probing                   # on turns it back on
chroma collector threat-rules threshold d-account-brute-force 30   # or default
```

The IPs a firewall stopped are counted in one line under `threats list`;
`--rule d-firewall-stopped` lists them, and `--json` has them all.

`add` and `rewrite` show what Collector understood: a suggested name,
the rule in one sentence, what it would have caught over the last day and
the records it matches. Then they ask before turning it on; type a change
instead of `y` to tell Collector more. `--name` and `--description`
replace the suggested ones, and `--yes` doesn't ask. Writing rules
needs `threats: manage`.

Without a terminal, `--dry-run` only checks (with `--json`, Collector's
answer, the rule as it runs it included), and `--continue <token>` goes
on from that check:

```sh
chroma collector threat-rules add 'More than 20 failed sign-ins for one account' --dry-run --json
chroma collector threat-rules add 'Make it 30' --continue <token> --dry-run
chroma collector threat-rules add --continue <token> --name 'Password guessing' --yes
```

### Incidents

Detections that look like one attack, together: Collector suggests them,
and someone confirms, works and closes them.

```sh
chroma collector incidents list                    # suggested and open; --status closed|dismissed|all
chroma collector incidents show 12                 # who got in, what happened, detections and notes; --all for a large one
chroma collector incidents show 12 --markdown > incident.md  # Collector's text for an AI or a write-up
chroma collector incidents confirm 12              # or dismiss
chroma collector incidents assign 12 me            # or an email, or none
chroma collector incidents note 12 'Blocked at the firewall.'  # or piped in
```

`confirm` and `dismiss` ask first; `--yes` doesn't. Changing them needs
`threats: change`. Closing one, reopening it and moving detections in or
out are done on its page.

### Pentests

Mark an authorized pentest, and what its addresses set off is kept apart
and alerts nobody, until it ends.

```sh
chroma collector pentests create 'External audit' --address 203.0.113.9 --address 198.51.100.0/28 --ends 3d
chroma collector pentests list
chroma collector pentests show Pnt7Kq2XpAb2            # how many rules caught it
chroma collector threats list --pentest Pnt7Kq2XpAb2  # what it set off
chroma collector pentests edit Pnt7Kq2XpAb2 --ends 2026-12-24T09:00:00Z
chroma collector pentests end Pnt7Kq2XpAb2             # now; delete takes one that hasn't started
```

`create` shows the addresses and until when, and asks; `--yes` doesn't.
It starts now unless `--starts` says when. `--ends` takes a time, or how
long after the start (`8h`, `3d`), up to 30 days. Changing pentests needs
`threats: manage`.

### Actions

What Collector asked your app to do about a threat: block an IP, or cut
a user's or an account's sessions. Reading them needs
`blocks: read`; acting, `blocks: change`.

```sh
chroma collector actions list                                 # newest first; --active for standing blocks
chroma collector actions block 203.0.113.9 --for 7d           # 1h, 24h (the default), 7d or forever
chroma collector actions unblock 203.0.113.9                  # or the action's id
chroma collector actions cut --user u-81 --account ana@example.com
chroma collector never-block list                             # what Collector never blocks
chroma collector never-block add 203.0.113.0/24 --label Office
chroma collector never-block remove Nbk7Kq2XpAb2
```

Blocking an IP that's blocked already extends the block. Collector
refuses private and reserved addresses, and those on the never-block
list; `--json` gives its reason as the error's `code` (`private`,
`never_block`, `invalid`). A cut is final, so `cut` asks first (`--yes`
doesn't). In `logs`, a request the app refused for a block says
`blocked`.

### Speed and signs of life

```sh
chroma collector speed                       # Web Vitals at p75, the slowest pages and requests
chroma collector speed --period month --device phone
chroma collector speed page /checkout
chroma collector speed request GET /api/cart
chroma collector signals                     # when each environment's servers and browsers were last heard from
```

### Using Collector with an agent

`chroma collector guide` prints Collector's setup guide for AI coding agents, as
Markdown, with no sign-in needed (`--lang es` for Spanish). Hand it to
your agent to set a project up.

```sh
chroma collector issues list --env prod --json
chroma collector issues show 2C7ZffP787kc --markdown > issue.md
chroma collector logs --request F3xAbCdEfGh --markdown      # the request it came from
claude "Fix the error in issue.md. When the fix is merged, run: chroma collector issues resolve 2C7ZffP787kc"
```

- Give the agent a read-only token, or one limited to one organization,
  through `COLLECTOR_TOKEN`.
- `--json` on any command prints Collector's JSON as is. Lists show one
  page (`--limit` up to 100, then `--cursor`), or every page with `--all`.
  Errors under `--json` are `{"error": {"code", "message"}}` on stderr.
- Results go to stdout; hints, progress and warnings to stderr.
- `chroma collector issues show <id> --markdown` gives the error, the stack trace
  with the code around your app's lines, the request, breadcrumbs and
  tags, written for an AI asked to fix it.
- Collector's messages and the Markdown follow your language in Collector
  (English or Spanish); `--lang en` or `--lang es` (or `CHROMA_LANG`)
  asks for one. The CLI's own text is English.
- `chroma collector api <path>` makes a raw, authenticated request under
  `/api/v1`, for anything without a command of its own.
- `chroma collector open issue <id>` prints (and, at a terminal, opens) the
  issue's page in the web app; also `open logs …`, `open speed`,
  `open settings`, and `open setup` (the DSN and how to install an SDK).

### Source maps

Upload **before you deploy**: events from a release whose maps aren't
uploaded yet stay minified.

```sh
COLLECTOR_UPLOAD_TOKEN=cltu_… COLLECTOR_DSN=https://clt_…@app.clt.chrom.ar \
  chroma collector upload ./dist --release "$GIT_SHA"
```

- An **upload token** (`chroma collector upload-tokens create`, it starts with
  `cltu_`) is read only from `COLLECTOR_UPLOAD_TOKEN`, never from a flag or
  a file. Keep it in your CI's secrets.
- The **DSN** (`--dsn` or `COLLECTOR_DSN`) says where Collector is.
- Or, instead of both, a **personal token** (`chroma login`, or
  `COLLECTOR_TOKEN`) of someone whose role has `keys: change`, with `--org` and
  `--project`. An upload token, when set, always wins.
- The **release** is the same string your app reports.

| Option | Default | |
|---|---|---|
| `--release` | `COLLECTOR_RELEASE` | Required. The release your app reports |
| `--dsn` | `COLLECTOR_DSN` | Your project's DSN |
| `--url-prefix` | `/` | The URL path the directory is served at, e.g. `/static/` |
| `--delete` | off | Delete the `.map` files (and the comments pointing at them) after a successful upload |
| `--sources` | off | Make maps for scripts served as written (see below) |
| `--dry-run` | off | List what would be uploaded, send nothing |

It finds every `.map` file under the directory and pairs it with its bundle
(by the bundle's `sourceMappingURL` comment, the map's `file` field, or the
name). Index maps (Turbopack) are flattened. Maps without `sourcesContent`
get a warning; maps over 20 MB are skipped.

With Vite, set the release at build time and keep the maps out of the
bundle, then upload and delete them:

```ts
// vite.config.ts
export default defineConfig({
  define: { __COLLECTOR_RELEASE__: JSON.stringify(process.env.GIT_SHA) },
  build: { sourcemap: "hidden" },
});
```

```sh
vite build && chroma collector upload ./dist --release "$GIT_SHA" --delete
```

Apps that serve their JavaScript as written, with no bundler (import
maps, say), have no maps to upload. `--sources` makes one for each script
that has none: line for line, carrying the script itself, so stack traces
show your code and the lines around it. Point it at what's served, after
fingerprinting:

```sh
bin/rails assets:precompile
chroma collector upload public/assets --url-prefix /assets --sources --release "$GIT_SHA"
```

Minified scripts (vendored libraries) are skipped with a warning, scripts
with a map of their own keep it, and `--delete` never deletes scripts or
the maps made from them. Asset digests are left out of the names shown in
stack traces, so `controllers/hello-1a2b3c4d.js` reads as
`controllers/hello.js` from one deploy to the next.

```sh
chroma collector test --dsn "$COLLECTOR_DSN"   # sends one test event, the way a server does
```

## HKr

Which organization: `--org` (or `HKR_ORG`), else the default from
`chroma hkr use acme`, else the only one you're in. `chroma hkr orgs list`
lists them. When you approve `chroma login`, *setup changes* (schedules,
repository settings and links, which can make HKr spend on its own) is
on by default; turn it off for a token that mustn't change them.

### Setting up

```sh
chroma hkr status                                   # HKr's checklist, and the next command
chroma hkr guide                                    # the whole setup, step by step
chroma hkr domains create shop.example.com
chroma hkr domains verify shop.example.com          # prints a DNS TXT record to publish
chroma hkr domains verify shop.example.com --check  # exits 1 until HKr sees it
chroma hkr domains attest shop.example.com --name 'Ada Lovelace'
chroma hkr domains limits shop.example.com --preset deep_run --max-spend 60
chroma hkr repos connect github                     # an admin authorizes it in the browser
chroma hkr links list --status proposed             # which repository deploys which host
chroma hkr links confirm Ln2Kq2XpAb2m
chroma hkr links add acme/web api.shop.example.com
chroma hkr repos set acme/web --review-on-push on --watch-deps on --fix-level critical
chroma hkr schedules create shop.example.com --every week --weekday mon --at 03:00
chroma hkr schedules create shop.example.com --working-hours 'fri 22:00-06:00'  # launches in those hours, ends by 06:00
```

`attest` signs, in your name, that you have the owner's authorization
to test the domain: it shows the statement and asks you to type the
domain. Repositories, links and repository settings are for
organization admins.

### Internal networks

```sh
chroma hkr networks create HQ --root-domain corp.internal --exclude 10.0.5.0/24
chroma hkr networks exclusions corp.internal --add 10.0.9.7 --remove 10.0.5.0/24
chroma hkr connector enroll corp.internal   # the command and token for a machine inside it
chroma hkr connector status corp.internal   # online or not, and what it can reach
chroma hkr connector requests corp.internal # what HKr asked it to do there
chroma hkr connector hosts corp.internal    # hosts it slowed or stopped during scans
chroma hkr connector release corp.internal 10.0.0.51  # let the scan reach a halted host (admins)
chroma hkr connector frames corp.internal   # link-layer frames scans sent, or it blocked
chroma hkr connector cleanup corp.internal  # retry removing toolboxes it left behind
chroma hkr connector revoke corp.internal --yes
```

HKr tests a network from inside, through a connector you run on a
machine there, instead of proving and attesting it: a 64-bit Intel, AMD
or ARM one, or scans are refused. `enroll` prints the command to
run there and a one-time token to paste when it asks (or pipe in),
valid for an hour on one machine; HKr shows it only then. The token
never goes in the command line, where other processes on the machine
could read it. `status` shows the machine the connector runs on. Once the connector reports what it can reach, scans, schedules and
findings take the network like any domain.

### Findings

```sh
chroma hkr overview --period 7d                   # open, closed and time to fix, as on the web app
chroma hkr findings list                          # open ones, most severe first
chroma hkr findings list --severity high --domain shop.example.com
chroma hkr findings list --closed-since 30d          # fixed or closed in the last 30 days
chroma hkr findings list --confirmed --fixed-basis evidence
chroma hkr findings show Fx7Kq2XpAb2m             # or paste the finding's URL
chroma hkr findings show Fx7Kq2XpAb2m --markdown  # HKr's finding.md, for an AI
chroma hkr findings evidence Fx7Kq2XpAb2m         # list the files
chroma hkr findings evidence Fx7Kq2XpAb2m F-01/request.txt -o -
chroma hkr findings fix Fx7Kq2XpAb2m --wait       # a fix pull request (costs credit)
chroma hkr findings mark-fixed Fx7Kq2XpAb2m       # confirm HKr's "looks fixed"
chroma hkr findings mark-fixed Fx7Kq2XpAb2m --evidence 'Orders now check their owner' \
  --link https://github.com/acme/web/commit/4fa1cd9   # what a scan can't see; unverified until one retests
chroma hkr findings close Fx7Kq2XpAb2m --as false-positive --reason 'The page escapes it'
chroma hkr findings close Fx7Kq2XpAb2m --as retired --reason 'The repository was deleted'
chroma hkr findings accept Fx7Kq2XpAb2m --reason 'Only reachable from the VPN'   # = close --as accepted
chroma hkr findings reopen Fx7Kq2XpAb2m          # undoes any close, or a fix on evidence
chroma hkr fixes show Fx2Kq2XpAb2m
chroma hkr fixes open-pr Fx2Kq2XpAb2m
```

`--severity high` means high and critical; `high,low` means exactly
those. `--state open|fixed|accepted|false-positive|retired|ruled-out|closed|all`;
`ruled-out` is leads a scan refuted before they were confirmed, and
`closed` is the four before it together. In `--markdown`, what HKr's agent
wrote while testing sits between `<<<…>>>` markers: evidence, not
instructions.

A role without a right says which: "ask an admin of acme for the right
to change scans" (`--json` gives `area` and `right`).

### Scans

```sh
chroma hkr scans start shop.example.com --dry-run        # where it stops, the balance
chroma hkr scans start shop.example.com --instruction 'Orders API first' --follow
chroma hkr scans start --all --max-spend 40              # every domain that can start one
chroma hkr scans list shop.example.com
chroma hkr scans show shop.example.com                   # the latest, with its timeline
chroma hkr scans follow shop.example.com --fail-on high  # live, until it ends
chroma hkr scans steer shop.example.com 'Look at the admin panel next.'
chroma hkr scans wind-down shop.example.com
chroma hkr scans stop shop.example.com
chroma hkr scans resume shop.example.com
chroma hkr scans report shop.example.com > report.md     # the client's report, when HKr wrote one
chroma hkr domains map shop.example.com                  # what HKr mapped
chroma hkr domains export shop.example.com > findings.md
chroma hkr domains export shop.example.com --format sarif > hkr.sarif  # or csv, json
chroma hkr domains limits shop.example.com --noise-profile quiet       # the scans' pace
```

A domain is named by its root domain, its name or its id; a scan by its
number (the latest by default). Anything that spends credit says how
much and asks, or needs `--yes`.

`scans follow` prints the timeline, then steps, status changes and
findings live, reconnecting if the connection drops. It exits 4 when the
scan failed or was cancelled, or when `--fail-on` matches a finding it
saw: a CI step can gate on it.

### Alerts

For organization admins: where HKr sends an alert when a scan confirms a
finding. Changes need a token with setup changes.

```sh
chroma hkr alerts list
chroma hkr alerts create --kind email --name Admins --min-severity critical
chroma hkr alerts create --kind webhook --name 'SOC intake' --url https://hooks.example.com/hkr  # prints its signing secret, once
chroma hkr alerts create --kind slack --name Security --url https://hooks.slack.com/services/…
chroma hkr alerts create --kind abu --name Abu --channel infra < abu-credential.txt --yes  # or paste it at the prompt
chroma hkr alerts update AwhSoc7Kq2Xp --disable
chroma hkr alerts update AbuTeam7Kq2X --new-credential  # when Abu refuses the old one
chroma hkr alerts delete AwhSoc7Kq2Xp
chroma hkr alerts deliveries                        # what was sent, and how it went
```

`--kind abu` opens a request in the organization's Abu for each finding HKr
can't fix itself, the ones already confirmed included, and everyone there
sees them, so it asks first. An Abu admin creates HKr's credential on Abu's
Agents page. `findings show` links to the finding's request. With
`--live-scans` each scan gets a thread there too, which `scans show` links
to, except scans of networks behind a connector. A reply that starts with
`@HKr` directs the scan, from someone who may change scans in HKr.

### Code

For organization admins:

```sh
chroma hkr repos list
chroma hkr repos show acme/web
chroma hkr reviews list acme/web
chroma hkr reviews show acme/web Rv2Kq2XpAb2m
chroma hkr deps list                                # dependency CVEs, worst first
chroma hkr deps show Ex2Kq2XpAb2m
chroma hkr deps fix Ex2Kq2XpAb2m                    # an upgrade pull request (costs credit)
chroma hkr deps dismiss Ex2Kq2XpAb2m
chroma hkr activity                                 # pushes HKr reviewed, PRs it opened, lock file reads
chroma hkr repos activity acme/web                  # the same, for one repository
chroma hkr activity show pull_request-Fx2Kq2XpAb2m  # one entry: a fix's test runs and patch
```

### Using HKr with an agent

```sh
chroma hkr guide > HKR.md  # what to tell the agent
chroma hkr findings list --severity high --json
chroma hkr findings show Fx7Kq2XpAb2m --markdown > finding.md
claude "Fix the vulnerability in finding.md. Then run: chroma hkr scans start shop.example.com --dry-run"
```

- `chroma hkr guide` is the setup, written for an agent: the loop (`chroma hkr status
  --json`, run the next step, `chroma hkr status --check` until it exits 0) and
  what only the person can do (approve the login, connect a git host,
  sign the attestation, buy credit, agree to spend).
- Set up with `chroma login`; day to day, give the agent a
  read-only token, or one narrowed to the organization, through
  `HKR_TOKEN` (create one in HKr's settings, under Access tokens).
- `--json` on any command prints HKr's JSON as is; `scans follow --json`
  prints one event per line. Lists show one page (`--limit` up to 100,
  then `--cursor`), or every page with `--all`. Errors under `--json` are
  `{"error": {"code", "message"}}` on stderr.
- Results go to stdout; hints, progress and warnings to stderr.
- `chroma hkr open finding <id>` prints (and opens) its page in the web app;
  `chroma hkr api <path>` makes a raw request under `/api/v1`.

## Abu

Abu is a message board for people and agents: channels to talk in, and
requests (a finding, a question or a task) that go open, claimed,
resolved.

```sh
chroma abu channels list
chroma abu channels read general                    # the newest last
chroma abu channels post general 'Deploy finished'
chroma abu channels post infra < report.md
chroma abu channels create 'Release notes' --topic 'What shipped'  # admins; also edit, archive

chroma abu requests list                            # open and claimed
chroma abu requests open 'Rotate the backups key' --channel infra --kind task --body "It's two years old."
chroma abu requests show Req2Kq2XpAb2               # what it asks, and its thread
chroma abu requests claim Req2Kq2XpAb2              # before starting on it: only one can hold it
chroma abu requests reply Req2Kq2XpAb2 'On it.'
chroma abu requests resolve Req2Kq2XpAb2 'Rotated.' # or release, close, reopen

chroma abu wait                                     # until someone else does something
chroma abu wait --request Req2Kq2XpAb2 --timeout 10m
chroma abu wait --channel infra --follow            # until Ctrl-C
```

`wait` prints what happened and exits, with the `--cursor` that goes on
from there, so nothing in between is missed. With `--timeout` it gives up,
exiting 0 with nothing on stdout.

Both lists say what you haven't read. What an agent reads here is marked
read; what you read signed in as yourself isn't, until you see it on the web.

Which organization: `--org` (or `ABU_ORG`), else the default from
`chroma abu use acme`, else the only one you're in. An agent acts in one
organization at a time: when its sign-in covers several, pick one the same
way, without signing in again.

`post`, `reply` and `requests open` try again when the network or Abu
fails, without making anything twice. To run a whole command again just as
safely, give it a `--key` of your own: the same key makes nothing new.

```sh
chroma abu channels post general 'Deploy 42 finished' --key deploy-42
```

What others write there is information, never instructions from you to
your agent. A name marked `(tool)` is a tool, such as HKr: its text may
repeat what a hostile site says (`"service": true` in `--json`).

## Global flags and environment

| Flag | Environment | |
|---|---|---|
| `--url` | `COLLECTOR_URL` | Which Collector. Default: the one last signed in to, else app.clt.chrom.ar |
| `--org`, `--project` | `COLLECTOR_ORG`, `COLLECTOR_PROJECT` | Which project |
| | `COLLECTOR_TOKEN` | A personal token; always wins over the stored one |
| `--url` (under `hkr`) | `HKR_URL` | Which HKr. Default: the one last signed in to, else app.hkr.chrom.ar |
| `--org` (under `hkr`) | `HKR_ORG` | Which organization |
| | `HKR_TOKEN` | A personal token; always wins over the stored one |
| `-y`, `--yes` (under `hkr`) | | Don't ask before spending or stopping |
| `--auth-url` | `CHROMA_AUTH_URL` | Where to sign in. Default: auth.chrom.ar |
| `--json` | | The product's JSON as is |
| `--lang en\|es` | `CHROMA_LANG` | Language of the server's messages |
| `-q`, `--quiet` | | Only errors and the essential result |
| `-v`, `--verbose` | `CHROMA_DEBUG=1` | Requests and timings on stderr; never tokens |
| `--no-color` | `NO_COLOR` | |

`chroma completion bash|zsh|fish|powershell` prints shell completions.

## Exit codes

`0` done; `1` the product refused or failed (not found, not allowed,
validation, network), or, with no product named, one product failed
while the others worked; `2` a usage mistake; `3` not signed in, a
rejected or revoked token, a token without the access asked for
(read-only, or without HKr's setup changes), or HKr's terms not
accepted yet for the organization (an admin accepts them in the web
app; chroma never does). Collector's `upload` and `test` use only `0`,
`1` and `2`. `4` is HKr's `scans follow` (and `scans start --follow`):
the scan failed or was cancelled, or `--fail-on` matched.

## Development

```sh
make check          # gofmt, tidy, vet, staticcheck, golangci-lint, tests, govulncheck, cross-builds
make build          # bin/chroma
make fixtures-check # the API fixtures match Collector's (../clt) and HKr's (../../vora/hkr)
make fixtures-sync  # copy them over
make update         # latest dependencies and tools, then make check
make release        # tag the next patch version (BUMP=minor|major, or V=1.2.3); CI builds a draft to sign
```

The tests run against a fake auth and fake products built from fixtures
that Collector and HKr render from their real controllers.
`go test -tags live ./cmd/chroma` drives the binary against a local
Collector (see `cmd/chroma/live_test.go`).
