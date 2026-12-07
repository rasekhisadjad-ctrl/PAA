# Persistence and menu creation

POST /api/teams/{id}/businesses returns the committed node. If save fails it returns HTTP 500 and leaves the in-memory tree unchanged. The SQLite reader accepts plain JSON and gzip. A previous executable can use a backup made with its own version.
