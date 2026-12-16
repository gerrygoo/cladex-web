# Planning

Forward-looking scoping for Cladex: where the tool is going, not what it does today.
`docs/PLAN.md` is the as-built spec and session-sized slice log; this directory is the
scratch space that precedes it — sketches, state diagrams, and open questions for
features not yet designed into a slice. Something here graduates into `docs/PLAN.md`
(or a GitHub issue) once it's actually scheduled; until then it's a proposal, not
documentation of shipped behavior.

One level up, [`docs/product/`](../product/README.md) maps the product tracks and their
growth edges, sized roughly; an edge picked from there gets its design doc here.

## Conventions

- **Diagrams are Mermaid**, in fenced ` ```mermaid ` blocks inside plain markdown.
  GitHub renders them natively, they're plain text (diffable, editable without a
  drawing tool), and they're the same format `docs/guia/` already leans on for
  structure. `stateDiagram-v2` is the default kind, since most of what we're modeling
  here is a quote or project moving between named states.
- **Every diagram doc says what's shipped vs. proposed.** These started as whiteboard
  photos of the *next* state machine, layered on top of one that's partly already
  built (see `internal/store/pipeline.go`, `docs/guia/glosario.md`'s "Estados"
  section). A diagram that silently mixes current and proposed states is misleading,
  so each doc calls out the delta explicitly.
- **Source sketches live in `sketches/`**, named `YYYY-MM-DD-topic.png`. Keep the
  original alongside its translation — the Mermaid version is an interpretation, and
  disagreements about what a hand-drawn arrow meant get resolved by looking at the
  source, not by trusting the transcription.
- Spanish terms are kept as the actual state/label names (they're product
  vocabulary, same as `docs/PLAN.md`'s "borrador"/"emitida"); surrounding prose is
  English, matching the rest of `docs/`.

## Index

| Doc | Covers |
|---|---|
| [Ciclo de vida: cotización → proyecto → cobro](ciclo-de-vida-cotizacion-a-cobro.md) | The 2026-10-05 whiteboard: quote states, post-issue project pipeline, and a proposed payment sub-status (PPD/PUE) |
| [Hitos: proyectos y facturas](hitos-proyectos-y-facturas.md) | M4 and facturación built; gates superseded by Estados del proyecto. Implementation order for the two docs above: M4 proyectos, M5–M8 facturación, the decisions behind it and the questions still open for Emilio |
| [Facturas: timbrado digital y envío](facturas-timbrado-y-envio.md) | Built 2026-10-20, stamping in production since 2026-11-14: CFDI stamping through an external PAC and delivery to recipients: states before/after each step, cancellation, tracking model, dependencies |
| [Dashboard: Mis pendientes y Equipo](dashboard.md) | #72 and #70: the home page's pendientes, the admins' team view, and seguimiento periods derived from the audit log |
| [Órdenes de compra a proveedores](ordenes-de-compra-a-proveedores.md) | Designed 2026-10-22, built 2026-11-05 (#64, #65; #21 closed): tracking and generating Cladex's own O.C. to suppliers for what a proyecto needs |
| [Notificaciones y trabajos en segundo plano](notificaciones-y-trabajos.md) | Designed 2026-10-23; N1–N3 (runner, email, avisos) built, #18/#19 closed; N4 WhatsApp blocked on Meta (#84): the SQLite job runner (#19) and WhatsApp + email notifications (#18), first used for the seguimiento reminder |
| [Tipos de cotización](tipos-de-cotizacion.md) | Designed 2026-10-28 for #53, T1 and T2 built: split the quote series (numbering, terms, PDF and builder behavior) from the catalog familia, so prefixes are labels, not keys |
| [Estados del proyecto](estados-del-proyecto.md) | Decided 2026-11-03, built 2026-11-10: facturación, entrega and cobro as three states derived in a view (#63, #66, #67), real stamping plus manual mode, supplier per familia |
| [Leads y listas de precios](leads-y-listas-de-precios.md) | 2026-11-18 for #82; L1 (margins per tipo), L2 (leads) and L3 (price lists) built: margins per tipo de cotización, leads outside Pronóstico, and price lists by familia, as three slices |
| [Flujo de efectivo](flujo-de-efectivo.md) | Designed 2026-12-15 for #95, F1–F4 built: cuentas por cobrar and por pagar in one admin view, amounts only from facturas with ISR/IVA retenciones split, Vencido first, weekly/monthly summary per moneda, bank-balance projection with history, Excel export; slices F1–F4 |
| [Gastos de operación](gastos-de-operacion.md) | Started 2026-12-15 for #96, G1 (the gastos permission on the user) built: expense CFDIs uploaded and validated, approval, reembolsos, month close, and their place in the flujo de efectivo; open questions listed |
