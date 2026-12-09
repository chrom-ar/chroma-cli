# Setting HKr up

HKr tests your domains the way an attacker would, and fixes what it
finds in your code. This is how to get it there, for a person or for
their coding agent. Each step is one command; `chroma hkr status` always says
which one is next.

## The loop

```sh
chroma hkr status          # what's done, what's left; the last line is "Next: <command>"
chroma hkr status --check  # the same, and exits 1 while a required step is left
chroma hkr status --json   # the state as HKr sends it: step keys and web pages, no commands
```

Run the command on `chroma hkr status`'s `Next:` line (on stderr), then
`chroma hkr status --check` again, until it exits 0. Optional steps (a git host, links, schedules) make fixes and
recurring scans possible; they never block it.

## Signing in

```sh
chroma login          # opens auth.chrom.ar in the browser; the person approves
chroma login --agent  # the same, for a coding agent: it asks for an agent's token
chroma whoami
```

An agent signing in runs `chroma login --agent`: the approval then asks
"Is this for an agent?" with Yes pre-selected, and the person can change
it. An agent's token is marked in HKr, and chroma's help is written for
an agent.

The person approves the login in their browser and picks the token's
toggles:

- **Read only**: it can look, not change anything.
- **Only <organization>**: other organizations don't exist for it. It
  narrows to the organization selected in the web app, so switch to the
  right one there first.
- **Setup changes**: schedules, repository settings and links; HKr may
  spend on its own. It's on by default; the person decides.

Set up with a token that has setup changes; day to day, use a read-only
one, or one narrowed to the organization, through `HKR_TOKEN`.

## The steps

```sh
chroma hkr domains create shop.example.com          # the domain to test
chroma hkr domains verify shop.example.com          # prints a DNS TXT record to publish
chroma hkr domains verify shop.example.com --check  # exits 1 until HKr sees it
chroma hkr domains attest shop.example.com --name 'Full Name'
chroma hkr scans start shop.example.com --dry-run   # where it would stop, the balance
chroma hkr scans start shop.example.com --follow    # asks first: it spends credit
chroma hkr repos connect github                     # optional: for fix pull requests
chroma hkr links list --status proposed             # which repository deploys which host
chroma hkr links confirm Ln2Kq2XpAb2m
chroma hkr repos set acme/web --review-on-push on --watch-deps on
chroma hkr schedules create shop.example.com --every week --weekday mon --at 03:00
```

For an internal network, tested from inside instead of proven and
attested:

```sh
chroma hkr networks create HQ --root-domain corp.internal --exclude 10.0.5.0/24
chroma hkr connector enroll corp.internal   # prints the command and token for a machine inside it
chroma hkr connector status corp.internal   # until it's online and has reported what it reaches
```

## What only the person can do

An agent stops and asks the person for these:

- **Approving the login** in the browser (`chroma login`).
- **Running the connector** on a machine inside the network, which the
  person picks (64-bit Intel, AMD or ARM): `chroma hkr connector enroll`
  prints the command and the token to paste.
- **Publishing the DNS record** that `chroma hkr domains verify` prints, if the
  agent can't change DNS itself.
- **The attestation.** `chroma hkr domains attest` records, in the person's
  name, that they have the owner's authorization to test the domain.
  Show them the statement and let them run it. Never pass
  `--statement-accepted` on their behalf without their explicit say-so.
- **Connecting a git host**: `chroma hkr repos connect` opens a page where an
  admin of the organization, signed in, authorizes it.
- **Accepting HKr's terms.** If HKr says the organization hasn't
  accepted its terms, stop: an admin of the organization accepts them
  once, for everyone, at the URL it gives (exit 3, `terms_not_accepted`).
  There is no command to accept them, and an agent never accepts them.
- **Buying credit**, in the web app (`chroma hkr status` shows the link).
- **Spending**: `chroma hkr scans start`, `chroma hkr findings fix`, a schedule or a
  fix level ask first. Pass `--yes` only when the person said so.

## When the token can't

When a command fails because of the token's own limits (it's read-only,
it was made without setup changes, or it only sees another organization),
chroma exits 3 and lists every fix. Under `--json`, the error's `fixes`
say who can take each one:

- `"by": "agent"`: take it yourself (unsetting `HKR_TOKEN`, when the
  token `chroma login` keeps can do it), then run the command again.
- `"by": "person"`: stop, and show the person the command (`run`) or
  the page (`url`) it names.

Never choose a token's access for the person: they pick it when they
approve.

## Then, day to day

```sh
chroma hkr findings list --severity high
chroma hkr findings show Fx7Kq2XpAb2m --markdown
chroma hkr findings fix Fx7Kq2XpAb2m --dry-run
chroma hkr scans follow shop.example.com --fail-on high
```
