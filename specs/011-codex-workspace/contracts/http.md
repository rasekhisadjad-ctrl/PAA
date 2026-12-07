# HTTP contracts

All /api/assistant routes require PAA authentication. GET status reports setup requirements. POST connect starts the per-user runtime. GET models returns runtime catalog. Conversation list/create/read/send/stop/history are account and workspace checked. GET resources filters authorized metadata, with bounded pagination. POST actions performs a named allowlisted internal operation. SQL uses existing reporting scope. Changes return conflict on running analysis or stale fingerprint. All JSON messages are escaped in the UI. No arbitrary RPC method forwarding.
