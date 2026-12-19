# 12. Use Vue for the Demo Frontend Instead of Svelte

## Status

Accepted

## Context

The Vendora frontend is a **demo artifact**, not a core deliverable. It exists to make the project tangible during the walkthrough and, if time allows, to sit alongside the E2E tests. The plan already lists it as a cut line, so the API, worker, saga, and observability are the real portfolio signal, and a 50-line static `index.html` would satisfy the demo requirement. Any decision here is therefore about _if_ we build something beyond a static page, _what_ to build it in.

Two constraints shape the choice more than technical merit:

1. **The author is going to be learning Vue at university.** Coursework, assignments, and upcoming evaluations use Vue (Composition API, Pinia, Vue Router). Writing Svelte for this project means context-switching between two frameworks on the same days, which slows both down. Writing Vue means the demo doubles as practice, every component built here reinforces what is being learned for class.

2. **Svelte is newer and less mature as an ecosystem.** Svelte 5 introduced runes, which was a substantial rewrite of the component model; the ecosystem of libraries, tutorials, and answered questions lags behind Vue's. For a project that already carries a lot of new technology (NATS, JetStream, outbox, saga, reaper, OTel), adding a frontend framework whose patterns are still settling compounds the risk. Learning Svelte for its own sake is not the point of this project, because the point is the backend architecture.

On pure technical merit, Svelte would be a perfectly reasonable choice. Its compiled output is smaller, reactivity is more direct, and the SFC syntax is cleaner for small apps. But "smaller bundle for a demo that may not ship" is not the axis that matters. The axes that matter are: **learning continuity**, **ecosystem maturity**, and **how much of the author's finite time goes to fighting tools instead of demonstrating architecture**.

There is also a job-market consideration. Vue has significantly more open positions than Svelte in the Brazilian and international markets, and the portfolio is ultimately aimed at hiring. Practicing Vue in this project creates reusable evidence for interviews, components, patterns, and a working app a recruiter can inspect, that Svelte would not.

## Decision

If the frontend is built beyond a static demo page, it will use **Nuxt 3** (Vue 3 + Composition API), and **not Svelte / SvelteKit**.

- Use **Nuxt 3** with `<script setup>`, Composition API, and its built-in **file-based routing**, no manual Vue Router wiring.
- Use **Pinia via `@pinia/nuxt`** for state if the state is non-trivial; skip it otherwise.
- Use **Nuxt's built-in Vite** as the bundler, Nuxt wraps Vite, so the tooling is the same one SvelteKit would use.
- Enable **SSR** (Nuxt's default) even though the demo is behind an API, the goal is learning Nuxt's full model, not optimizing for the demo's network profile.
- Keep the frontend **outside the critical path**: it must not block the backend phases, and it must be droppable without invalidating any other deliverable.
- If the frontend is ultimately dropped (cut line), this ADR stands as the recorded reasoning for a future attempt, a second portfolio piece that reuses the same API.

Svelte is not rejected on technical grounds. It is deferred because **time is the binding constraint, the university curriculum is Vue/Nuxt, and the project's value is in the backend, not in the framework choice**. Choosing Nuxt over raw Vue is the same trade, Nuxt is what the coursework uses, so the demo doubles as practice.

## Consequences

- **Positive:**
    - Zero context-switch cost between coursework and project work, Nuxt's file-based routing, `useFetch`/`useAsyncData`, and auto-imports are the exact patterns appearing in class.
    - The demo frontend reinforces Nuxt skills that are immediately testable in class and reusable in interviews.
    - Direct parallel with SvelteKit: both are meta-frameworks (routing + SSR + data-fetching built in), so the mental model developed here transfers cleanly if Svelte is explored later.
    - Ecosystem maturity: Nuxt, Pinia (`@pinia/nuxt`), Vuetify, PrimeVue, `@nuxtjs/opentelemetry`, and Vitest all have stable releases and large communities, fewer surprises when wiring OTel traces into the frontend for the demo.
    - Job-market alignment: Nuxt dominates Brazilian and international Vue listings (often listed as "Vue/Nuxt"), so portfolio evidence compounds across applications.
    - SSR is a bonus skill: `useFetch` on the server, hydration, and Nitro's server routes are each worth a paragraph in an interview.
    - The API contract (`POST /checkout`, `GET /orders/{id}`, etc.) is framework-agnostic,the frontend can be rewritten in SvelteKit later without touching the backend.

- **Negative:**
    - More framework to learn at once than raw Vue: Nitro (server engine), file-based routing conventions, `useFetch`/`useAsyncData` semantics, and the SSR/CSR boundary are each their own surface.
    - SSR does not add value for a demo behind an API,every page is authenticated and API-driven, so SSR's SEO and first-paint benefits are wasted. The cost (server runtime, hydration) is paid for the learning, not for the demo.
    - Nuxt's abstraction layers (auto-imports, Nitro, `useFetch`) hide Vue Router and `fetch`, debugging becomes "is this Nuxt or Vue?" for a while.
    - Slightly more boilerplate than Svelte for the same demo, and a larger runtime bundle than SvelteKit's compiled output, irrelevant for a demo behind an API, but worth noting for accuracy.
    - The author does not get to explore Svelte's design philosophy in this project; that exploration is deferred to a separate, focused experiment where its trade-offs can be evaluated without coupling to Vendora's timeline.
    - If the university curriculum shifts to a different framework next semester, the Nuxt investment ages quickly, but that is a property of all framework choices, not specific to this one.
