# pgControlPlane

Minimal prototype of the PostgreSQL control plane.

Run locally:

```sh
cd pgControlPlane
make run
```

Endpoints:
- POST /api/v1/login {"username":"admin","password":"admin"} -> {"token":"..."}
- GET /api/v1/clusters -> list clusters (requires Authorization: Bearer <token>)
- POST /api/v1/clusters -> create cluster

This project is a starting point and uses an in-memory store and a demo JWT secret.
