# Gastos de operación

Design for #96, started 2026-12-15; G1 (the permission) built and deployed; G2 (upload), G3 (validation) and G4 (approval, reembolsos, corrections, deletion, per-gasto history in gasto_eventos) built. G5 makes the month-wide history list from the same events. Cladex's operating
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

2. **A month closes by the calendar, not by a job.** A month is closed once its last day
   has passed in Mexico City (from 00:00 of the 1st of the next month), derived on every
   read, so nothing can fail to run. The reminder two days before the close is a job on
   the existing runner (#19). (Agreed 2026-12-15.)
3. **SAT checks are #94's**, as they are: the SAT's validity of the CFDI (Facturoporti)
   and the EFOS list, on upload and re-checked like supplier facturas. (Agreed.)
4. **A refused upload is kept as an attempt.** Cases a and b (Cladex's data wrong, PPD)
   and c when cancelled save nothing as a gasto; each attempt is a row with its reason,
   and the "Pedir refacturación" pendiente (priority muy alta, Mis pendientes #72)
   points at it, completing itself when the corrected XML is uploaded. (Agreed.)
5. **"Pedir refacturación" completes itself** when the uploader saves a factura whose
   CfdiRelacionados name the attempt's, or from the same emisor for the same total; a
   gasto saved with the attempt (d) is then replaced (replaced_by) and leaves the list.
   (Agreed 2026-12-15.)
6. **The G03 question keeps the upload** as an intento por_confirmar, so "Subirla de todas
   formas" and "Cancelar y pedir refacturación" need no files again. (Agreed.)
7. Cladex's RFC, razón social, código postal and régimen fiscal for check a come from
   the emisor configuration facturación already has.

## Slices

| Slice | What |
|---|---|
| G1 ✅ | The gastos permission on Usuarios |
| G2 ✅ | Upload a gasto: XML parsed, category, "¿Cómo pagaste?", comment; duplicates refused |
| G3 ✅ | Validation (a–d, f) and the "Pedir refacturación" pendiente |
| G4 ✅ | Approval and reembolsos |
| G5 | Monthly table, filters, totals; month close and its reminder; history |
| G6 | Gastos de operación in the flujo de efectivo |
