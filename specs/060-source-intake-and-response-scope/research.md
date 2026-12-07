# Findings

The previous file upload truncated copies at 64 MiB. The browser folder route used multipart parsing with a finite part limit and duplicated data in a temporary archive. Swagger walked one nested branch until the 900-row traversal cap. The operation picker used that expensive parser before showing its options.
