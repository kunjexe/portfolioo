# Portfolio design plan: "Live systems lab"

Subject: Kunj's portfolio. Audience: hiring engineers and recruiters for backend roles.
Primary job: prove backend skill by letting a visitor push requests through a running system.

## Review against the brief
- First instinct was a dark terminal page with an acid-green accent and monospace labels.
  That is what every developer portfolio does, so it was dropped.
- Second instinct was a boxes-and-arrows architecture diagram. Replaced with a toy marble run:
  every marble is a request, the rate limiter is a gate with a visible token bucket, and
  rejected marbles pile up in a 429 bin. It is the same architecture, but it moves and you can break it.
- Space Grotesk + JetBrains Mono dropped for a condensed signage face and a hyperlegible body face.

## Tokens
| Name | Light | Dark | Use |
|---|---|---|---|
| Ultramarine | #1F2BD1 | #1520A0 | hero field, nav, footer |
| Paper | #EEF0FF | #0E1240 | content sections |
| Ink | #0A0F3D | #E8EAFF | text |
| Butter | #FFD23F | same | requests in flight, primary buttons |
| Mint | #3DDC97 | same | served / shipped |
| Tomato | #FF4D2E | same | 429 / turned away (never used for text) |

Type: (v1) Big Shoulders Display; replaced by Roboto Slab in v2, see below.
fits a machine room). Atkinson Hyperlegible for body. No monospace, no all-caps labels.

Colour carries meaning everywhere: butter = in progress, mint = done/served, tomato = rejected.
The project list reuses it (status marble per project), so the legend is learned once in the hero.

## Layout
```
[ultramarine]  nav: Kunj ............ Lab  Work  Roadmap  GitHub
               headline + intro  |  marble run (SVG, clickable machines)
               buttons + figures |  "how this machine works" panel
[paper]        About: 3 short paragraphs, left aligned, 65ch
[paper]        Work: big rows, name in display type, status marble, stack words
[ultramarine]  Roadmap: real sequence (v1 now -> v2 split) as steps
[paper]        Contact + footer
```
Left aligned throughout. One motion moment: the marbles (user triggered). Nothing else animates.

## Data contract the Go backend should serve (frontend falls back to a local simulation)
- `POST /lab/ping` -> `200 {"id":42,"latency_ms":14,"tokens_left":5}` or `429` with `Retry-After`
- `GET /lab/events` (Server-Sent Events) -> `data: {"id":42,"status":"stored","latency_ms":14}`
Set `API` at the top of the script to the backend base URL including the version prefix (for example `https://api.example.com/api/v1`) to switch from simulation to live. The full contract is in `api/openapi.yaml`; milestone 1 is in `docs/milestone-1.md`.

## v2 changes (Kunj's references: ashishtewari.in, uzy777.dev)
- Type is now Roboto Slab (headings) + Atkinson Hyperlegible (body).
- Framed hero, floating pill nav, case-study cards; mouse-reactive dot sky (own canvas code, no library).
- Latest push widget. With `API` unset it reads `https://api.github.com/users/kunjexe/events/public`
  (public repos only). Go endpoint to add so private repos show too:
  - `GET /github/pushes` -> `[{"repo":"Inventory-Management","private":true,"message":"add keyset pagination","url":"...","at":"2026-12-13T17:57:00Z"}]`
  - Call GitHub with a fine-grained token server-side, cache the result for 5 minutes in Redis, never send the token to the browser.
