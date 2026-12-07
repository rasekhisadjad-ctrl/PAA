# Research

The previous reset endpoint revoked the target account's sessions before returning success. The frontend then attempted to refresh User Management using the revoked session if the administrator was the target.
