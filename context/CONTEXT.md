# context/ — Factory Contract

> **Role:** Stable truth for Clocktower. Everything in `context/` describes *what* the system must do, *how* it looks, and *where* it runs. Do not place temporary notes, scratchpads, or active task checklists here—those belong in `work/`.

## Index

| File / Folder | Purpose | When to Read |
| :--- | :--- | :--- |
| `product-brief.md` | Functional requirements for user UI, services, media highlights, telemetry, and admin monitors. | Any feature design, UX, or API planning. |
| `invariants.md` | Non-negotiable security, operational, deployment, and development rules. | Before making architecture, auth, API, or deployment changes. |
| `design-system.md` | Clocktower Default visual aesthetic, `--ct-*` tokens, `data-ct-*` hooks, and `custom.css` override contract. | Any UI/frontend design or styling work. |
| `deployment-contract.md` | Target Ubuntu/Docker Compose/reverse-proxy environment, networks, mounts, and runtime boundaries. | Infrastructure, container, config, mount, or env-var work. |
| `integrations/` | Uniform Shelf of external data-boundary contracts (OIDC/Forward Auth, `docker-proxy`, host JSON exports, weather). | Whenever implementing or mocking a specific external integration. |

## Maintenance Rules

- **Single Source of Truth:** If a rule belongs in `invariants.md` or `deployment-contract.md`, link to it rather than restating it elsewhere.
- **Tech-stack agnostic until decided:** Keep `context/` focused on contracts and requirements. Implementation stack decisions belong in `work/decisions/` first; only update `context/` once a contract itself changes.
- **No stale docs:** Whenever an approved ADR or feature changes an invariant, mount path, or integration contract, update the corresponding file in `context/` in the same change.
