# HTTP contract

Authenticated POST to /api/swagger-compare accepts multipart inputs for base and next, each with a file or a saved version ID. It streams NDJSON progress and results by default and supports existing downloadable formats with the appropriate format and exportStyle query options.
