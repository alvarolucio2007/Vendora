# 8. Use Svelte Instead of React for the Future Frontend

## Status

Proposed (Subject to Change)

## Context

The Vendora backend is the primary focus right now, while the frontend is not built yet and will come later. When we do start building the frontend, we want a framework that is easy to pick up without getting bogged down in heavy abstractions or complex mental models. React has a large ecosystem, but its hook rules, re-render mental model, and boilerplate can feel heavier than needed, especially for a backend-heavy project where frontend work is secondary and raw rendering speed differences are marginal. Svelte compiles components into lean JavaScript and stays closer to standard HTML, CSS, and plain JS/TS, making code easier to read and reason about even when HTML/UI isn't the main focus.

## Decision

We will plan to use **Svelte** rather than **React** when building Vendora's future frontend.

- Treat Svelte as a compiler-driven approach that stays closer to idiomatic JavaScript/TypeScript and standard web markup rather than relying on heavy runtime abstractions.
- Keep frontend adoption deferred until the core backend foundations are in place, while keeping the decision open to revisit once frontend requirements become concrete.
- Favor readability, low cognitive friction, and straightforward JS/TS mental models over marginal runtime performance gains (since the system is backend-heavy and performance differences are minor here).

## Consequences

- **Positive:** Lower learning friction and cleaner, more readable JS/TS code for backend-focused development; avoids heavy React mental models; marginal performance upside from compilation (though secondary for a backend-heavy app).
- **Negative:** Smaller third-party component/library ecosystem compared to React, potential adjustment when switching between backend Go and frontend tooling, and the choice may still change before frontend development actually begins.
