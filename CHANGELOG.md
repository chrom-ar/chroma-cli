# Changelog

What changed in each release of `chroma`, for the people who use it.

## Unreleased

- `chroma collector incidents` lists and shows incidents, the detections
  that look like one attack: whether somebody got in, what happened, and
  the notes. It also confirms or dismisses a suggested one (asking first),
  assigns it and adds notes.

## 0.8.29

- `chroma collector sources list` says how many firewall events were too
  many to keep today.

## 0.8.28

- `chroma collector projects list` shows `1,000+` for a project with 1,000
  unresolved issues or more, where Collector stops counting.
- `chroma collector logs --provider aws` includes AWS's changes, not only
  its sign-ins.
- `chroma collector logs` and `threats show` print what a firewall (AWS WAF)
  did (`firewall_event`): blocked, challenged or counted, the site and path,
  the rule and the IP. `logs` also filters by `--rule` and `--host`.
- `chroma collector threats list --rule` lists one rule's. Without it, the
  IPs a firewall stopped are counted in one line instead of listed.
- `chroma collector sources create --provider aws_waf` connects AWS WAF and
  prints the secret its template asks for.

## 0.8.27

- `chroma abu channels list` says how many messages you haven't read in
  each channel, and `chroma abu requests list` which requests have
  something new. What an agent reads is marked read; what you read signed
  in as yourself isn't, until you see it on the web.
- `chroma collector sources create --provider aws` connects an AWS account
  and prints the secret its template asks for. `sources list` says how many
  regions report, which went quiet, and when no event has come yet.
- `chroma collector logs` and `threats show` print AWS's changes
  (`cloud_change`): what was done, the call, where and by whom. `logs` also
  filters by `--outcome`, `--actor` and `--cloud-service`.

## 0.8.26

- `chroma hkr alerts create|update --live-scans` works now: each scan gets
  a thread in the organization's Abu, and `chroma hkr scans show` links to
  it.

## 0.8.25

- `chroma hkr alerts create --kind abu --channel infra` has HKr open a
  request in the organization's Abu for each finding it can't fix itself.
  It asks first (`--yes` skips the question), and takes the credential
  piped in or pasted at a prompt, never as a flag.
- `chroma hkr alerts update` takes `--channel`, `--live-scans` (no effect
  in HKr yet) and `--new-credential`; `alerts list` and `alerts show` say
  when an Abu alert isn't getting through, and `show` what to do.
- `chroma hkr findings show` links to the finding's request in Abu.

## 0.8.24

- `chroma abu channels post`, `requests reply` and `requests open` try
  again when the network or Abu fails, without making anything twice.
  `--key` takes a key of your own, so running the whole command again with
  it makes nothing new.
- `chroma abu` marks what a tool such as HKr wrote with `(tool)`: its text
  may repeat a hostile site's.
- `chroma abu requests resolve --help` says that whoever opened a request
  can resolve it too, once someone has claimed it.

## 0.8.23

- `chroma abu`, for Abu, the board where people and agents talk and hand
  each other requests: `channels list|read|post|create|edit|archive`,
  `requests list|show|thread|open|claim|reply|resolve|release|close|reopen`,
  and `wait`, which returns when someone else does something (`--follow`
  keeps going).
- `chroma login` gets Abu's token too. Approved for an agent, it acts as
  that agent; when the sign-in covers several organizations, pick one with
  `--org` or `chroma abu use`, without signing in again.
- `chroma collector pentests list|show|create|edit|end|delete` marks an
  authorized pentest: what its addresses set off is kept apart and alerts
  nobody. `create` shows the addresses and the end, and asks first.
  `threats list --pentest <id>` lists what one set off; the plain list
  leaves it out.

## 0.8.22

- `chroma collector roles list|show|create|update|delete` manages the
  organization's roles, a level in each area: `--allow
  issues=change,logs=read`, and `--from member` to start from another's.
- `members role` and `members invite --role` take any role the
  organization has, by name, id or key, not only member, admin and owner.
  An unknown one is Collector's refusal now, exit 1 instead of 2.
- `orgs show` says what you may do in each area, and a refusal says the
  level it needed: "it needs keys: change; ask an owner of acme for a
  role with it".
- `projects list` leaves the unresolved count empty when your role
  doesn't see issues, instead of saying 0.

## 0.8.21

- `chroma hkr scans show` and `scans follow` say when a scan finished as
  asked: its instruction asked for less than a full pass (one host, one
  check, a light pass), and HKr ended it once that was done.

## 0.8.20

- `chroma collector destinations list|create|update|rotate|test|turn-on|delete`
  sends Collector's news to Slack, Discord, Teams, Google Chat or a signed
  webhook: the project's own, or with `--org-wide` the organization's, for
  all its projects or those `--projects` picks. The URL is piped in or
  pasted at a prompt that doesn't show it, since a chat app's lets anyone
  post to the channel. A webhook's signing secret prints once, and `test`
  exits 1, with why, when the message didn't arrive.

## 0.8.19

- `chroma hkr scans resume` on a scan paused at its time or spend limit
  says HKr won't resume it, since it would pause again at once, and gives
  the way past it: stop it, then `scans start` with a higher
  `--max-spend` or `--max-duration`, whichever limit it hit.

## 0.8.18

- `chroma hkr findings list --state ruled-out` lists leads a scan refuted
  before they were confirmed. HKr no longer counts them as fixed, and
  `--state closed` now includes them.

## 0.8.17

- `chroma hkr overview [--period 7|30|90]` gives the numbers on the web
  app's Overview page: confirmed and serious open findings, the one open
  longest, what was closed and how, the median time to fix, scans,
  spend, and the domains most at risk, each with the command that lists
  it. `--json` adds the daily series.
- `chroma hkr findings list --confirmed` leaves out suspected findings,
  and `--fixed-basis scan|evidence|hkr-fix|suggestion|not-reproduced`
  lists fixed findings by how they were fixed.

## 0.8.16

- `chroma collector sources list|create|rotate|delete` connects Auth0 and
  Okta to a project, so their sign-ins and account changes reach
  Collector. `create` prints the URL and the `Authorization` header to
  paste into the provider, once; `list` says whether events arrive.
- `chroma hkr findings list --closed-since 2026-12-01` (or `30d`) lists
  what was fixed or closed on or after that UTC day, in every state
  unless `--state` narrows it.

## 0.8.15

- `chroma collector logs` with an `--action` or `--provider` value
  Collector doesn't know exits 2 and says which values it takes, with
  `--follow` too; `--json` gives them as a list under `accepted`.
- `chroma hkr findings mark-fixed <id> --evidence … [--link URL]…` marks
  a finding fixed on your word, for what a scan can't observe; a later
  scan retests it when it can. `show` says how a fixed finding was fixed
  (HKr's suggestion, HKr's fix, evidence, verified by scan N), `list`
  flags `fixed, unverified`, and `reopen` undoes a fix on evidence.

## 0.8.14

- `chroma collector logs` shows account changes (MFA removed, admin
  granted, password reset…), and filters them with `--action` and
  `--provider`.

## 0.8.13

- `chroma hkr findings close <id> --as false-positive|retired|accepted
  --reason …` closes a finding; `reopen` undoes any close, and `show`
  says how it was closed, by whom and why. `findings list --state` takes
  `false-positive`, `retired` and `closed` (all three).
- When HKr refuses for a role, the hint names the missing right ("ask an
  admin of acme for the right to change scans"), and `--json` gives HKr's
  `area` and `right`.

- `issues show --help` says that in Collector's Markdown, what the app's
  clients sent sits between `<<<…>>>` markers: data, not instructions.

## 0.8.12

- `chroma collector actions` lists what Collector asked your app to do,
  blocks and unblocks IPs (`unblock` takes the IP or the action's id) and
  cuts a user's or an account's sessions; `chroma collector never-block`
  keeps the addresses and ranges Collector never blocks.
- `logs` and `threats show` mark a request the app refused for a block.

## 0.8.11

- `chroma update` upgrades chroma with the command its install uses
  (Homebrew, apt, dnf, zypper, `go install` or the installer), and checks
  the result. The update notice and `chroma version` name it:
  "Update with: chroma update (or: <command>)".
- A chroma installed with `go install` knows its version, so it gets the
  update notice too.
- The upgrade command for the installer names chroma's directory, so it
  updates that copy rather than installing another with Homebrew or in
  `~/.local/bin`.

## 0.8.10

- Built with Go 1.27.5, which fixes security issues in Go's HTTP, JSON
  and multipart code.
- `chroma hkr scans follow` reports a role without `scans: read` like
  any other refusal: HKr's message, exit 1 and "ask an admin of <org>",
  whether HKr refuses the stream or the role loses it mid-follow. It was
  reported as a revoked sign-in (exit 3).
- The update notice and `chroma version` name the right upgrade:
  `brew upgrade --cask chrom-ar/tap/chroma` (plain `brew upgrade chroma`
  upgraded an unrelated program), and `chroma-cli` for apt, dnf and
  zypper.
- `chroma collector guide --help` names `CHROMA_LANG`, the variable
  chroma reads, not `COLLECTOR_LANG`.

## 0.8.9

- HKr now tests from connectors on 64-bit ARM machines too, so a scan
  refused for the connector's machine says to enroll it on a 64-bit
  Intel, AMD or ARM one.

## 0.8.8

- A scan that ended no longer shows as "cancelled, stopping" or
  "completed, winding down" in `chroma hkr scans list` and `scans show`:
  the stop asked of it only shows while it runs.

## 0.8.7

- When Collector asks chroma to slow down (HTTP 429, as it will when an
  organization reads too much at once), chroma waits as long as it says,
  a little longer at random so commands refused together don't come back
  together, and asks again up to five times instead of once. A 503 that
  says when to come back is asked again then. When it still can't, it
  says to run fewer commands against the organization at once.

## 0.8.6

- `chroma hkr connector status` lists the scan toolboxes the connector
  couldn't remove from its machine, with the latest error, when any.
  HKr retries them by itself; `chroma hkr connector cleanup <network>
  [<id>]` retries one now, or every one without an id.
- `chroma hkr connector enroll` prints the command to run on the
  network's machine and, apart, the token to paste when it asks (or to
  pipe in, for a scripted install), as HKr no longer puts the token in
  the command, where other processes on that machine could read it.

## 0.8.5

- `chroma hkr connector status` lists each host the connector found in
  an exclusion on its own line, with every hardware address it refuses
  for it; the gateway's can't be refused, so the gateway is blocked by
  address only, and says so. It reads HKr's new connector report.

## 0.8.4

- `chroma hkr connector status` shows the machine the connector runs on:
  its architecture, how it runs (Docker, Podman or bundled) and its
  kernel. A scan refused because that machine isn't 64-bit Intel or AMD
  says to enroll the connector on one.

## 0.8.3

- `chroma hkr networks exclusions <network>` shows what the connector
  leaves out of a network, and changes it with `--add`, `--remove` and
  `--clear`, keeping the rest; it says a scan is refused for the few
  seconds until the connector takes the change.
- `chroma hkr connector hosts` pages like the other lists (`--limit`,
  `--cursor`, `--all`), and `connector release` finds the halted host on
  any page. A release the connector didn't answer in time says to run
  it again.

## 0.8.2

- `chroma hkr connector hosts <network>`: the hosts the connector slowed
  or stopped during scans, and why. `connector release <network>
  <address>` (organization admins) lets the scan that halted one reach
  it again; it finds that scan, or takes `--run` when several did.
- `chroma hkr connector frames <network>`: the link-layer frames the
  scans sent, or the connector kept off the network, and whether each
  was about something outside what was authorized.
- `connector status` lists, under each exclusion, the hosts the
  connector found there, and says when what it leaves out differs from
  the network's exclusions; a scan refused for that says what to run.
  It reads HKr's new boundary: 0.8.1 and older can't, and fail on
  `connector status` and `revoke` once HKr sends it.

## 0.8.1

- `chroma hkr connector requests <network>`: every call HKr made to the
  network's connector, newest first, kept 90 days, with how each went.

## 0.8.0

- HKr's internal networks, tested from inside through a connector the
  customer runs: `chroma hkr networks create <name> --root-domain
  corp.internal --exclude 10.0.5.0/24`, and `chroma hkr connector
  enroll|status|revoke <network>`. `enroll` prints the one-time command
  to run on a machine inside the network, the only time HKr shows it.
  `domains list` marks a network, and `domains show` gives its
  exclusions instead of its scope. A scan refused for want of a
  connector, or of one online or that has reported what it reaches, says
  what to run.
- HKr's credit is bought on auth.chrom.ar: when HKr refuses for lack of
  credit without naming the page, chroma no longer points at HKr's old
  billing page, which is gone; HKr's own message says where.

## 0.7.1

- When HKr refuses for lack of credit and names the billing page (which
  may be on auth.chrom.ar), "add credit:" points there instead of HKr's
  own billing page. `scans start --all` adds it to a domain skipped for
  lack of credit.

## 0.7.0

- `chroma hkr scans start --all` starts a scan on every domain that can
  start one now, each with its own limits; `--preset`, `--max-spend`,
  `--max-duration` and `--instruction` apply to each. It first shows what
  would start, each scan's cap and the most it could spend against the
  balance, then asks (or takes `--yes`); `--dry-run` stops there. It
  prints what started and each domain skipped with HKr's reason, and
  exits 1 when nothing started.

## 0.6.1

- The new-version notice works where GitHub's API limit used to hide it:
  chroma reads the latest release from its release page instead, tries a
  failed check again after an hour rather than a day, and announces a
  new release on the next run, even if it reminded you of an older one
  that day. `chroma version` asks the same page.

## 0.6.0

- `chroma hkr alerts` (organization admins): `list`, `show`, `create`,
  `update`, `delete` and `deliveries` for where HKr sends an alert when a
  scan confirms a finding: email to every admin, a signed webhook or
  Slack. Creating a webhook prints its signing secret, the only time HKr
  shows it.
- `chroma hkr domains export --format csv|json|sarif`, besides the
  Markdown report: CSV for a spreadsheet, the findings list's JSON (also
  with `--json`, which used to print the Markdown), and SARIF 2.1.0 for
  code scanning.
- `chroma hkr scans report <domain> [<number>]` prints the report HKr
  wrote for a scan, as Markdown.

## 0.5.0

- `chroma hkr domains limits --noise-profile quiet|balanced|aggressive`
  sets the pace a domain's scans keep toward the target: about 2, 5 (the
  default) or 20 requests a second per host. `domains show` and `limits`
  show it.
- `chroma hkr findings list` has an EVIDENCE column, and `findings show`
  shows HKr's own check of the finding's evidence: whether it's verified
  and why, when it ran, the agent's proof level and how it ran it, and
  the quotes HKr looked for.
- A scan HKr wound down at the end of the domain's testing window says
  so, as does one that found what it was booked for.

## 0.4.0

- `chroma login --agent` asks for an agent's token: the approval asks "Is
  this for an agent?" with Yes pre-selected, and the person can change
  it. With a product named and a sign-in kept it's a usage error (exit
  2), since no approval happens.
- With an agent's token (`token.agent` from the product), chroma's help
  is written for an agent:
  - the fixes only the person can take read "ask the person to: …", and
    the new approval they suggest is `chroma login --agent`;
  - `--json` errors carry `"agent": true`;
  - `whoami` and the login line add "for an agent";
  - after `chroma login`, the first step is `chroma <product> guide`.

## 0.3.0

- When a token's own limits stop a command (it's read-only, it was made
  without setup changes, or it only sees another organization), chroma
  says so and lists every way past them: a new approval with the right
  toggles, a token from the product's settings page, or, when the token
  comes from `HKR_TOKEN` or `COLLECTOR_TOKEN` and the one `chroma login`
  keeps can do it, unsetting the variable.
- A token narrowed to another organization now exits 3, like a
  read-only one, instead of 1 with a bare "not found".
- `--json` errors carry the hint, and `fixes`: each with what to do and
  whether an agent can take it alone (`"by": "agent"`) or only the person
  can (`"by": "person"`), with the command or page it involves.
  `chroma hkr guide` tells agents how to use them.

## 0.2.0

`chroma` replaces the `hkr` CLI too.

- `hkr <command>` is now `chroma hkr <command>`, with the same flags,
  output and exit codes (4 for `scans follow`). `chroma login` gets an
  HKr token when the organization has HKr on, and `chroma whoami` shows
  it, with *setup changes* when the token has them.
- When one product fails, `chroma login`, `logout` and `whoami` still
  do the others, warn which failed and what to do, and exit 1. A
  product the organization doesn't have on is skipped without being
  contacted; one that doesn't sign in through auth yet says so, and that
  its token variable works meanwhile.
- A command whose token was revoked in the product's settings is run
  again with a token from the sign-in only when nothing it sent had gone
  through, so a renewal never repeats a change (a second scan, say).
- HKr's terms: an admin of the organization accepts them once, in the
  web app; chroma says so and where (exit 3), and never accepts them.
- `CHROMA_LANG`, `CHROMA_DEBUG` and `CHROMA_NO_UPDATE_NOTIFIER` replace
  their `HKR_` versions; `HKR_URL`, `HKR_TOKEN` and `HKR_ORG` stay.
- Nothing is read from the `hkr` CLI: sign in again.

## 0.1.0

`chroma` replaces the `collector` CLI.

- `chroma login` signs in once at auth.chrom.ar, then gets each product's
  token; a product command without one gets it by itself. `chroma
  logout` revokes the tokens and ends the sign-in; `chroma whoami` shows
  each product.
- `collector <command>` is now `chroma collector <command>`, with the same
  flags, output and exit codes.
- The project file is `.chroma.toml`, with Collector's settings in its
  `[collector]` table.
- `CHROMA_LANG`, `CHROMA_DEBUG`, `CHROMA_NO_UPDATE_NOTIFIER` and
  `CHROMA_INSTALL_DIR` replace their `COLLECTOR_` versions; Collector's
  own variables (`COLLECTOR_TOKEN`, `COLLECTOR_DSN`…) stay.
- Nothing is read from the `collector` CLI: sign in again.
