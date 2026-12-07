# Design decisions

Store avatars outside the state snapshot to keep routine state persistence lean. Serve through authenticated requests and hold the browser preview only for the active session.
