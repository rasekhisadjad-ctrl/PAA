# API contract

POST /api/admin/users/{id}/reset-password accepts a JSON password with the existing minimum length. HTTP 200 returns ok and requiresLogin, which is true only for a self-reset. HTTP 500 indicates a storage failure and no successful reset.
