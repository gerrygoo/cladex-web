# Gastos de operación

Design for #96, started 2026-12-15; G1 (the permission) built. Cladex's operating
expenses (gasolina, alimentos, casetas, hospedaje, otros) uploaded with their CFDI XML,
validated on upload, approved, reembolsados and closed by month, and fed into the flujo
de efectivo (#95, [flujo-de-efectivo.md](flujo-de-efectivo.md)) as Gastos de operación,
apart from the costo de venta (cuentas por pagar, #94).

## Decisions

1. **The gastos permission is a flag on the user, not a role and not names in code.**
   `users.approves_expenses` (migration 0067), independent of admin/vendedor: the issue
   names three people "sean o no administradores". It allows approving and rejecting
   gastos, marking reembolsos paid, correcting or deleting gastos, and uploading to a
   closed month. An admin turns it on and off on Usuarios; nobody can change their own
   (like the role); the users audit triggers record each change. Nobody has it after
   the migration: an admin gives it to the three people the issue names.
   A gasto uploaded by someone with the flag is approved on upload.

## Open questions (for Gerry)

- **Month close.** The issue closes each month at 11:59 p.m. Mexico City on its last
  day. Proposed: a closed month is derived (a month is closed once its last day has
  passed in Mexico City), not a job flipping a flag, so nothing can fail to run; the
  reminder two days before is a job on the existing runner (#19).
- **SAT checks.** Reuse #94's SAT validity check (Facturoporti) and the EFOS list, as on
  supplier facturas: run on upload, re-checked like those.
- **"Pedir refacturación".** A pendiente of priority muy alta in Mis pendientes (#72)
  for whoever uploaded or tried to upload, completed when the corrected XML arrives.
  Needs a place to keep a rejected upload's reason when nothing was saved (cases a, b,
  c cancelled): proposed, a `gasto_intentos` row that the pendiente points at.
- **Validation inputs.** Cladex's RFC, razón social, código postal and régimen fiscal
  come from the emisor configuration facturación already has.

## Slices

| Slice | What |
|---|---|
| G1 ✅ | The gastos permission on Usuarios |
| G2 | Upload a gasto: XML parsed, category, "¿Cómo pagaste?", comment; duplicates refused |
| G3 | Validation (a–d, f) and the "Pedir refacturación" pendiente |
| G4 | Approval and reembolsos |
| G5 | Monthly table, filters, totals; month close and its reminder; history |
| G6 | Gastos de operación in the flujo de efectivo |
