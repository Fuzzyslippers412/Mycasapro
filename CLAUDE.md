# MyCasaPro

The private record of a home, and a work desk for the people who maintain it.
Full spec: `docs/mycasapro-premium-home-and-pro-plan.md`. Active visual system: `docs/mycasapro-visual-system.md` (it overrides the older cobalt palette in `docs/mycasapro-redesign-build-plan.md`).

## Non-negotiables

1. **The home is the primary object.** One lasting chronological record per home: repairs, rooms, systems, manuals, warranties, estimates, change orders, receipts, and the Home Team.
2. **No fake data, ever.** No seeded records, demo fallbacks, invented metrics, or stock house photos. Empty accounts look calm and intentionally empty. Tests may create data; the app may not.
3. **Private until the homeowner awards.** Before award, a contractor or guest never receives the street address, home name, internal IDs, household details, access instructions, or files that may carry location data. Contractors can never assign themselves a job. Enforce this in the API, not only the screen.
4. **Guest contractors need no account.** Links use 256-bit random tokens; only the SHA-256 hash is stored; links expire and can be revoked. Claiming a workspace requires confirmation through the email on the estimate.
5. **Quiet, specific design.** Newsreader for display, Instrument Sans for interface. Limestone `#f1eee7`, paper `#fbfaf6`, ink `#24251f`, juniper `#365747`, oxide `#9c513f`, brass `#a7743e`. Ruled sections and rows, not card grids.

Open requests to contractors are switched off in the API until trade, area, and credentials are really checked. Never describe anyone as "qualified" or "verified" unless the system checked it. Stripe stays disabled until late payments, provider errors, refunds, and disputes are handled.

## Map

- `app/` Go API. `internal/httpapi` handlers, `internal/store` memory and Postgres stores, `migrations/` applied automatically at startup.
- `web/` Next.js app. `cli/` local installer. `infra/` Compose, production, smoke test.
- `docs/index.html` is the live mycasapro.com page.
- `cli/internal/assets/compose.yaml` must stay identical to `infra/docker-compose.local.yml`.

## Rules for changes

- A store change needs the memory store, the Postgres store, and a test that passes on both. sqlmock alone does not prove SQL.
- Never edit a migration that has been released (000001-000009). Add a new one with both `.up.sql` and `.down.sql`.
- Put new features in their own files rather than growing `server.go`, `store.go`, `postgres.go`, or `project-workspace.tsx`.
- New routes need an ownership test from another homeowner, another contractor, and a guest.
- Check screens at 390px and desktop, with zero records.

## Verify

```sh
make test                 # Go (memory) and web types
make test-postgres        # the same Go tests on a throwaway Postgres
make test-e2e             # browser journeys, phone and desktop
cd app && go vet ./... && go test -race ./...
cd web && npm audit --omit=dev --audit-level=high && npm run build
MYCASAPRO_SMOKE_BUILD=1 sh infra/smoke-test.sh   # needs Docker
```

`MYCASAPRO_TEST_DATABASE_URL` selects the test database. Its name must end in `_test`.
If a check could not run, say so. Do not report it as passed.

## Ask first

Do not push, merge, tag, deploy, publish, buy, or turn on payments without the owner's explicit yes at that moment. Do not commit `infra/tunnel-*.sh` until they refuse a busy port and always clean up. Never print or commit `.env` files, `.local-run/`, or `var/`.
