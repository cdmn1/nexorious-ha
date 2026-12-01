# Changelog

## 0.102.0-ha01

- Initial Home Assistant add-on packaging.
- Bundle PostgreSQL 18 in the add-on container.
- Add Home Assistant Ingress and optional direct HTTP access.
- Persist database, generated secrets, uploads, and backups under `/data`.
- Run upstream database-role setup and migrations at startup.
