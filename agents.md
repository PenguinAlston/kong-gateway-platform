# Kong Gateway Platform — Development Conventions (agents.md)

This file defines the development standards for the kong-gateway-platform repository. All contributors, including AI assistants, must follow these rules.

---

## 1. Repository Structure

- Backend Go code lives in `backend/`, layered as `cmd/`, `internal/`, `pkg/`
- Frontend React code lives in `frontend/`
- All documentation goes in `docs/`
- CI workflows go in `.github/workflows/`
- Database migrations go in `backend/migrations/`
- Task tracking file: `task.md` at repo root

## 2. Go Coding Standards

- Module path MUST use `PenguinAlston` (capital P and A). `penguinalston` lowercase is FORBIDDEN.
- Import grouping order: standard library, third-party, internal packages
- All errors must be handled; never discard them
- Handler layer uses `c.JSON` for responses; do NOT import external `response` packages that don't exist
- Struct and interface names must be self-explanatory
- Run `go mod tidy` before committing to keep `go.sum` in sync
- Delete files that define duplicate types instead of leaving conflicts

## 3. Frontend Standards

- Ant Design icon imports use PascalCase with `Filled`/`Outlined`/`TwoTone` suffix, e.g. `import { DashboardFilled } from '@ant-design/icons'`
- Form submission calls `form.sumit()` (form dot submit), never Chinese mixed into code
- JSX component references written as tags: `<Dashboard />`, `<Services />`
- All API requests go through `src/api/client.js`
- No duplicate prop definitions on the same component

## 4. Git Workflow

- All changes go through PR; do not push directly to main (except AI-assisted fixes with explicit user approval)
- Commit messages: English verb + short description, e.g. `fix: correct import path casing`
- CI must be green before merge
- Do not commit generated files other than go.sum, or node_modules

## 5. Kong Integration Conventions

- Management platform interacts with Kong ONLY through Admin API
- Never write directly to Kong's database
- Config changes must be saved to platform DB first, then pushed to Kong
- If Kong push fails, roll back the platform DB state
- Kong data plane and platform control plane are decoupled

## 6. AI Assistant Collaboration

- Before any change, list tasks in `task.md`
- Fix bugs: read files first, then edit
- After pushing, check CI results
- Chinese for documentation, English for code; Chinese explanations preferred in commits and PRs
- Verify import paths and file existence before referencing them

## 7. Testing & Verification

- No Go or Docker runtime available in the assistant environment; rely on GitHub Actions CI
- Local verification: `docker compose up` for full stack
- Frontend dev server: localhost:5173
