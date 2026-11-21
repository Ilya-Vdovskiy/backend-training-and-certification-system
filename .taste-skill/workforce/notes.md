# Workforce app screens

The screens answer: who is ready to work, and which concrete training or mentor action removes the next gap?

Objects: one primary position per employee; immutable issued program cycles; dated exact-version learning evidence; practical rubric versions; assigned mentors; due and overdue steps. Data comes from the API. Isolated browser fixtures use one program and named trainees only for UI verification.

Chosen direction: achromatic-ledger for long management sessions and evidence tables. Existing IBM Plex Sans and the established PWA palette, shell and controls are retained. The product's own object is its cycle and readiness ledger: material confirmations and test evidence are displayed separately for each real cycle. Status color is reserved for readiness, expiry and due states.

Browser checks: actual Vue components compiled in /tmp/training-workforce-browser; screenshots at 1440, 1024 and 390. The inspector returned zero failures. Empty space warnings come from the established shell's full-height canvas with a single honest program row, rather than fabricated extra programs. Existing shell labels account for small-text warnings. Fixed joined action text, made actions wrap with touch space, and reused the PWA input and inline-check classes.

Interactive smoke: create program with exact course UUID and dates; submit an assigned mentor's explicit pass with required rubric evidence; confirm an employee material in a specific cycle. All three send the expected API contract; no runtime console errors. Screenshots inspected for program list, mobile program form, practical review and current-cycle material reading.
