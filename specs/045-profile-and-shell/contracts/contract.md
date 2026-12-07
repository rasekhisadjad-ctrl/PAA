# Profile photo contract

GET /api/profile/photo returns the current account JPEG or 404. PUT accepts a raw JPEG or PNG, up to 8 MiB and 16 megapixels. DELETE clears the current account photo. Writes return 204. Bearer authentication is required.
