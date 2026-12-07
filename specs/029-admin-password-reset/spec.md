# Administrative password reset

- **FR-001** After resetting their own password in User Management, an administrator is directed to sign in with the new password. A reset of another user does not sign out the administrator.
- **FR-002** Password updates and session revocation succeed together. A failed save preserves the previous password and sessions and returns a failure.
