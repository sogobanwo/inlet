# Staff console

Where people who run Inlet credit unmatched deposits, approve tokens, add
customers and issue API keys. Everything on screen comes from the staff API
(`/admin/*` in `backend/`), and every change is written to the audit log.

It is served at `/staff` on the dashboard's address.

```bash
# from web/
INLET_API_URL=http://localhost:8080 pnpm --filter @inlet/console dev
# open http://localhost:3000/staff
```

The first account comes from the command line, because only an owner can add
others: see `backend/cmd/admin-bootstrap`.
