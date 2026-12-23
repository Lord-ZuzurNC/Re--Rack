## Summary

<!-- What changes and why. Link the issue: Closes #123. -->

## Checks

<!-- Tick what applies to this change. Mark the rest N/A. -->

- [ ] Go changes: `make test` passes
- [ ] Frontend changes: `npm run check`, `npm test` and `npm run build` pass in `frontend/`
- [ ] New Go paths or `frontend/src/lib/*.ts` modules: tests beside them kill their mutants
- [ ] UI changes: follow `docs/DESIGN.md`, checked in Latte, Frappe, Macchiato and Mocha
- [ ] Behaviour changes: `docs/API.md` or `docs/SPEC.md` updated
- [ ] Every change: no secrets, `.env` content, credentials or personal data in the diff

## Notes for reviewers

<!-- Risks, migrations, screenshots. Do not describe vulnerabilities here:
report them privately as explained in SECURITY.md. -->
