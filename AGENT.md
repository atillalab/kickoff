# Kickoff — AI agent usage

Query path for agents: `kickoff <command> --json`. Stdout holds only the
JSON document (`schemaVersion: 1`); diagnostics go to stderr. Never parse
human table output.

## Commands

```bash
kickoff sync   # all leagues; or: kickoff sync --league super-lig
kickoff matches --today --json   # all cached leagues merged (filters.league is "all")
kickoff matches --today --league super-lig --json   # single league
kickoff calendar --today --league super-lig --output matches.ics
kickoff calendar --today --all-leagues --select --open
kickoff matches --tomorrow --json   # single day after today; filters.tomorrow is true
kickoff matches --league champions-league --days 7 --timezone Europe/Istanbul --json
kickoff next --team Arsenal --json
kickoff next --league champions-league --team Galatasaray --json
kickoff leagues --json
```

Defaults: all cached leagues when `--league` is omitted
(`filters.league: "all"`, `organizations` lists the leagues included);
`--league NAME` filters to one. `--timezone Europe/Istanbul`.
`--days N` covers N calendar days in the given timezone, today included.

Multi-league freshness is an OR-aggregate: `hasCache` when any cache
loaded, `stale` when any loaded cache is stale, `source` carrying the
stalest snapshot's provenance. A league without cache is skipped with
a stderr warning naming its `sync` command; with no caches at all the
command exits 1 and stderr names `kickoff sync`.

## Envelope (matches / next)

```json
{
  "schemaVersion": 1,
  "command": "matches",
  "matches": [
    {"id": "fixturedownload-epl-2026-27", "sourceId": "27",
     "organization": "premier-league", "season": "2026-2027",
     "home": {"id": "ipswich", "name": "Ipswich"},
     "away": {"id": "liverpool", "name": "Liverpool"},
     "startTime": "2026-09-04T19:00:00Z", "status": "scheduled"}
  ],
  "filters": {"league": "all", "timezone": "Europe/Istanbul", "days": 7},
  "timezone": "Europe/Istanbul",
  "organizations": [{"id": "premier-league", "name": "Premier League"},
                    {"id": "super-lig", "name": "Süper Lig"}],
  "source": {"url": "https://fixturedownload.com/feed/json/epl-2026",
             "season": "2026-2027", "lastSuccessfulCheck": "2026-09-04T00:00:00Z",
             "lastAttemptAt": "2026-09-04T00:00:00Z", "lastAttemptError": ""},
  "freshness": {"hasCache": true, "ageSeconds": 3600, "stale": false},
  "generatedAt": "2026-09-04T00:01:00Z"
}
```

`startTime` is absent when the source gives no determinate kickoff;
`status` is then `"unknown"`. Never invent a time. In multi-league
output each match carries its own `organization`; `organizations`
lists exactly the leagues included (a skipped league is absent here
and named in a stderr warning).

## Exit codes and result meaning

| Exit | Meaning | Example |
| ---- | ------- | ------- |
| 0 | success, `matches` may be `[]` | no match that day / no upcoming game |
| 1 | data error, envelope still printed when possible | no cache, fetch failed, team not found |
| 2 | usage error, no envelope | bad flag, unsupported league/timezone |

Distinguish three states:

- **No matches** — exit 0, `matches: []`, `freshness.hasCache: true`,
  `stale: false`. Answer: "no match".
- **No or stale data** — `hasCache: false`, or `stale: true`
  (older than 30h), or non-empty `source.lastAttemptError`.
  Answer: "data unavailable/stale", never "no match".
- **Team not found** — exit 1, stderr names the team plus
  "did you mean" hints.

## Worked questions

"Bugün Premier League'de maç var mı?"

```bash
kickoff matches --today --league premier-league --json
# exit 0 + matches == []  -> no match today
# exit 1 + hasCache false -> no data; suggest 'kickoff sync --league premier-league'
```

"Bugün tüm liglerde hangi maçlar var?"

```bash
kickoff matches --today --json
# filters.league is "all"; group matches by their organization field
# organizations lists leagues included; a missing league means its
# cache is absent (stderr names its sync command), never "no match"
```

"Arsenal'in sıradaki maçı ne zaman?"

```bash
kickoff next --team Arsenal --json
# exit 0 + one match -> report startTime + opponent
# exit 0 + matches == [] -> team exists, no upcoming game scheduled
# exit 1 -> team not found (see stderr); try the suggested spelling
```

## Notes

- Team matching is case-insensitive (`"arsenal "` works).
- Data: fixturedownload.com, personal non-commercial use, refreshed
  ~daily via `kickoff sync` (once, all leagues). Postponements/cancellations
  have no explicit flag upstream; reschedules appear as changed `startTime`
  under a stable `id`. Champions League, Europa League and Conference
  League feeds cover the league phase only (no qualifiers or knockout ties).
  La Liga rounds whose kickoff is not announced yet arrive as `00:00:00Z`
  and are stored without `startTime`, so `matches` and `next` omit them
  until the source sets a time. An empty `next` for a La Liga team can
  therefore mean "time not announced", not "no fixture left".
  UEFA Nations League fixtures are fetched from ESPN's public `uefa.nations`
  scoreboard JSON endpoint, one season year at a time because the endpoint
  rejects multi-day date ranges, and use ESPN event IDs as source IDs.

## Maintainer notes (versioning — always apply after behavior changes)

- Versions are semver git tags (`v0.x.y`). The binary reports the tag
  via `-ldflags "-X main.Version=..."`; without it `--version` falls
  back to a dev pseudo-version.
- After any behavior or contract change, bump the local version:
  patch for fixes, minor for new/changed behavior while `0.x`.
  Update version references (`README.md` `go install`), commit, tag,
  push.
- Then always rebuild the local binary from a clean tree so `bin/`
  matches the source:

```bash
go build -ldflags "-X main.Version=$(git describe --tags --dirty)" -o bin/kickoff ./cmd/kickoff
```
