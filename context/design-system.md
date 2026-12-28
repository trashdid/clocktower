# Design System — "The Purple Claw"

Visual and UX contract for Clocktower. Framework-agnostic; exact CSS/component implementation will follow once the frontend stack is selected in `work/decisions/`.

---

## 1. Visual Identity & Aesthetic

- **Theme:** Dark glassmorphic UI ("The Purple Claw").
- **Surface Language:** Deep dark slate backgrounds paired with translucent frosted-glass cards, subtle luminous borders, crisp typography, and restrained glow accents.

## 2. Core Color Tokens

| Role | Hex | Usage Guidance |
| :--- | :--- | :--- |
| **Background Base** | Deep dark slate (exact surface ramp TBD in UI design) | Page canvas, layered glass surfaces, modals |
| **Primary Accent (Purple)** | `#a855f7` | Brand identity, primary highlights, focus rings, active states |
| **Secondary Accent (Cyan)** | `#38bdf8` | Informational metrics, links, cool telemetry states |
| **Tertiary Accent (Indigo)** | `#6366f1` | Gradient pairings with purple, subtle interactive accents |
| **Positive / Healthy (Emerald)** | `#10b981` | Online indicators, healthy containers, `OK` backup/security states |

## 3. Semantic Status Colors

- **Healthy / OK / Online / Cool:** Emerald (`#10b981`) and/or Cyan (`#38bdf8`).
- **Warning / Stale / Warm / Updates Pending:** Amber/Yellow family (exact token TBD to harmonize with dark slate).
- **Error / Unhealthy / Hot / Active Threat:** Rose/Red family (exact token TBD to harmonize with dark slate).

## 4. UX & Scalability Principles

- **Scannable at a Glance:** The hero, telemetry/weather bar, and admin summary pills should communicate system health immediately without opening modals.
- **Progressive Disclosure for Admin Details:** Admin monitors surface compact status pills in the main view and open dedicated detail modals/views on demand.
- **Large Group Ergonomics:** Groups like the 16-app *ArtCraft Creative Suite* must not overwhelm the page—design for collapsible/filterable sections and fast keyboard-driven lookup (quick search / command palette).
- **Graceful Fallbacks:** Missing user avatars fall back cleanly to initials/SVG badges; missing icons or unavailable stats render neat fallback states without layout shift.
