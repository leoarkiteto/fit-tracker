# FitTracker

A workout management application: a **React Native** mobile app and a **Go** backend (standard library HTTP + SQLite), with AI workout planning through a local **Ollama** model.

## Overview

FitTracker allows users to:
- Create workouts for each day of the week
- Define exercises, sets, reps, weight, and rest intervals
- Track actual workout executions and see weekly stats
- Record bioimpedance assessments and daily water intake

The product differentiator is the **use of Artificial Intelligence through AI Agents**, offered as premium features via subscription.

Development follows the project constitution (Clean Code, design patterns when necessary, simplicity/accessibility/speed). See `.specify/memory/constitution.md`.

## Stack

| Layer | Technology |
|-------|------------|
| Mobile | React Native 0.86 on Expo SDK 57, TypeScript (strict), React Navigation 7, AsyncStorage |
| API | Go 1.26.2, stdlib `net/http` (`ServeMux` patterns), SQLite via `modernc.org/sqlite` |
| Auth | JWT bearer tokens (`golang-jwt/jwt/v5`) + bcrypt password hashing |
| AI | `langchaingo` talking to Ollama at `http://localhost:11434` (default model `llama3.2`) |

The backend follows **vertical slice architecture**: every feature is a self-contained package under `apps/api/internal/<slice>/` that owns its domain, ports, use cases, HTTP handlers, SQLite adapter and test doubles — so a feature can be changed in one place.

## Project Structure

The repository is a monorepo managed with **pnpm** workspaces and **Turborepo**.

```
fit-tracker/
├── apps/
│   ├── mobile/                    # @fit-tracker/mobile: React Native (Expo)
│   │   ├── src/
│   │   │   ├── components/        # Reusable UI
│   │   │   ├── context/           # AppContext, AuthContext
│   │   │   ├── navigation/        # tab / stack / auth navigators
│   │   │   ├── screens/           # Auth, Home, Workouts, Bioimpedance, Water, Planning
│   │   │   ├── services/          # api.ts + config.ts (endpoints)
│   │   │   ├── storage/           # AsyncStorage helpers (token, profile id)
│   │   │   ├── theme/             # colors, spacing, typography
│   │   │   ├── types/             # shared TypeScript types
│   │   │   └── utils/             # helpers (temp client-side ids)
│   │   ├── App.tsx
│   │   └── package.json
│   │
│   └── api/                       # @fit-tracker/api: Go
│       ├── cmd/api/main.go        # composition root: database, signer, per-slice routers
│       ├── pkg/                   # shared infrastructure
│       │   ├── apperror/          # domain error + its HTTP status
│       │   ├── auth/              # bcrypt + JWT signing/validation
│       │   ├── database/          # SQLite connection + schema
│       │   └── httpx/             # auth guard, body limit, JSON responses, CORS
│       ├── internal/              # one package per feature slice
│       │   ├── user/              # register, login, social login, password reset, me, change password
│       │   ├── profile/           # profile read/update/delete (cascading)
│       │   ├── workout/           # workouts + exercises, today's list
│       │   ├── completedworkout/  # execution history + stats
│       │   ├── loadprogression/   # load suggestions: pending, applied, accept, reject
│       │   ├── bioimpedance/      # measurements, latest reading
│       │   ├── water/             # daily intake + goal
│       │   └── aiplanning/        # Ollama plan generation and acceptance
│       ├── Makefile
│       ├── package.json
│       └── README.md
│
├── package.json                   # root scripts (turbo) and the pnpm version
├── pnpm-workspace.yaml
├── turbo.json
└── README.md
```

Every slice repeats the same shape: `<slice>.go` (domain), `port.go` (outbound interfaces), `service/` (use cases, one file each), `handler/` (`Router()` plus one file per use case), `infrastructure/` (SQLite), and `mock/` (in-memory test doubles).

## How to Run

Run every command from the repository root.

### Install

```bash
pnpm install
```

This installs the dependencies of the whole workspace. Do not run `npm install` inside `apps/mobile`: it would create a second lockfile.

### API

```bash
export JWT_SECRET=my-secret          # required: the server refuses to start without it
pnpm --filter @fit-tracker/api dev   # or: make -C apps/api run
```

The API listens on `http://localhost:5000` by default; `GET /health` returns `200 OK`.

Instead of exporting `JWT_SECRET`, you can set it in `apps/api/.env`, a git-ignored file that you create yourself. Both commands above load it through `make run`; calling `go run ./cmd/api` directly does not.

AI features are optional: without a running Ollama (`ollama serve`, model pulled with `ollama pull llama3.2`) the rest of the API works and `GET /api/ai/planning/status` reports the backend as unreachable.

#### Changing the port

On macOS, the AirPlay Receiver uses port 5000, so the API exits with `address already in use`. Either turn the AirPlay Receiver off or choose another port with these two variables:

| Variable | Read by | Effect |
|----------|---------|--------|
| `API_PORT` | API | Port the API listens on, from 1 to 65535. The API refuses to start with an invalid value. |
| `EXPO_PUBLIC_API_PORT` | Mobile app | Port of the API URL the app uses in development. It does not change the production URL. |

Both default to `5000` when unset or empty. They are independent, so set them to the same value:

```bash
export API_PORT=5050
export EXPO_PUBLIC_API_PORT=5050
pnpm dev
```

`API_PORT` can also go in `apps/api/.env`, like `JWT_SECRET`. `EXPO_PUBLIC_API_PORT` cannot, because the app does not read that file. Restart the dev servers after changing either variable.

### Mobile app (React Native)

The app runs in a development build, not in Expo Go. Build and install it once per platform, and again after a native dependency changes:

```bash
pnpm --filter @fit-tracker/mobile exec expo run:ios       # iOS simulator
pnpm --filter @fit-tracker/mobile exec expo run:android   # Android emulator
```

Then start the dev server:

```bash
pnpm --filter @fit-tracker/mobile dev       # iOS simulator
pnpm --filter @fit-tracker/mobile android   # Android emulator
```

To start the API and the mobile dev server together, run `pnpm dev`.

The app targets `http://localhost:5000` (iOS simulator) and `http://10.0.2.2:5000` (Android emulator) in development — see `apps/mobile/src/services/config.ts`. Set `EXPO_PUBLIC_API_PORT` to use another port (see [Changing the port](#changing-the-port)).

## Tests

```bash
go -C apps/api test ./...            # or: make -C apps/api test
```

Each slice ships service unit tests that run without HTTP and without a database, wiring in the in-memory fakes from `apps/api/internal/<slice>/mock`.

## API

| Area | Routes |
|------|--------|
| Health | `GET /health` |
| Auth | `POST /api/auth/register`, `POST /api/auth/login`, `POST /api/auth/oauth/google`, `POST /api/auth/oauth/github`, `POST /api/auth/forgot-password`, `POST /api/auth/reset-password`, `GET /api/auth/me`, `PATCH /api/auth/change-password` |
| Profiles | `GET /api/profiles`, `GET/PUT/DELETE /api/profiles/{profileId}` |
| Workouts | `GET/POST /api/profiles/{profileId}/workouts`, `GET .../workouts/today`, `GET/PUT/DELETE .../workouts/{id}` |
| Executions | `GET/POST /api/profiles/{profileId}/completed-workouts`, `GET .../completed-workouts/stats`, `GET .../completed-workouts/{id}` |
| Load progression | `GET /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions`, `GET .../load-suggestions/applied`, `POST .../load-suggestions/{suggestionId}/accept`, `POST .../load-suggestions/{suggestionId}/reject` |
| Bioimpedance | `GET/POST /api/profiles/{profileId}/bioimpedance`, `GET .../bioimpedance/latest`, `DELETE .../bioimpedance/{id}` |
| Water | `GET/POST /api/profiles/{profileId}/water` (optional `?date=YYYY-MM-DD`), `DELETE .../water/{id}` |
| AI planning | `POST /api/ai/planning/generate`, `POST /api/ai/planning/accept`, `GET /api/ai/planning/status` |

These routes are public:

- `GET /health`
- `POST /api/auth/register` and `POST /api/auth/login`
- `POST /api/auth/oauth/google` and `POST /api/auth/oauth/github`
- `POST /api/auth/forgot-password` and `POST /api/auth/reset-password`
- `GET /api/ai/planning/status`

All other routes require an `Authorization: Bearer <token>` header.

## Implemented Features

- **Auth**: Sign up, login, social login (Google and GitHub), password recovery, JWT (24 h), current user, password change — no refresh token or logout endpoint yet
- **Profiles**: Read, update and delete (deleting a profile cascades to its workouts, executions, bioimpedance and water entries)
- **Workouts**: CRUD, days of the week, goals, today's list
- **Exercises**: Sets, reps, weight, rest, muscle group, notes
- **Execution**: Record a completed workout and duration; stats for total, this week and total minutes
- **Load progression**: Suggests raising or lowering an exercise's planned weight from the perceived effort and the sets completed; accepting a suggestion updates the workout, rejecting it changes nothing
- **Bioimpedance**: Create a measurement, history, latest reading, delete
- **Water intake**: Daily summary with a goal derived from body weight (35 ml/kg, 70 kg fallback), create and delete entries
- **AI planning**: Generate a weekly plan with Ollama, accept it (persists the workouts), and check backend status
- **Stats**: Completed workouts, this week, total minutes

## Known Gaps

- **No refresh token / logout** — tokens simply expire after 24 hours.
- **`/api/ai/planning/preview/{planId}` is not implemented** — `apps/mobile/src/services/config.ts` declares it, but the API only offers generate/accept/status.
- **No mobile tests** — only the API has automated tests.
- **No CI** — nothing runs `go test`, `go vet` or `gofmt` automatically.

## License

This project is private and for exclusive use.
