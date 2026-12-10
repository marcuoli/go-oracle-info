# Oracle session authentication context

`identity.ReadSessionAuthentication` reads six `SYS_CONTEXT('USERENV')`
attributes from the executing Oracle session through an admitted reader.
`SESSION_USER` is the session user, `AUTHENTICATED_IDENTITY` is the
identity used in authentication, and `AUTHENTICATION_METHOD` describes
the source authentication method. `CURRENT_SCHEMA` records default name
resolution, `PROXY_USER` identifies a database proxy when present, and
`ISDBA` records Oracle's indicator. Treat the returned values as private.

The result preserves exact text, SQL NULL and an empty result separately.
The borrowed cursor remains caller-owned. The JSON method uses a separate
bounded cursor and requires successful iteration and close. Oracle documents a 256-byte default return limit for SYS_CONTEXT. An authenticated identity can be a certificate distinguished name or a Kerberos principal name. The API preserves Oracle’s returned text. Callers establish whether their authentication method and identifier format permit a strict equality check. Applications own the decision to admit a connection or interpret privileges. [Oracle 19c SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_CONTEXT.html) · [Oracle 19c administrative authentication](https://docs.oracle.com/en/database/oracle/oracle-database/19/admin/getting-started-with-database-administration.html)

## Release and scope evidence

| Oracle source | Selected behavior | Qualification |
| --- | --- | --- |
| 9iR2, 10g Release 1 | Unsupported before SQL. The 10g Release 1 reference omits AUTHENTICATED_IDENTITY and AUTHENTICATION_METHOD. | Documentation and static rejection. |
| 10g Release 2 | The `WithVersion` functions admit numeric 10.2. The facade obtains the observed numeric version from the caller's handle. The existing major-only options lack the minor release needed to admit 10g. | The 10g Release 2 reference lists all six attributes. SQL*Plus returned one row on 10.2.0.1.0. |
| 11g, 12c, 18c, 19c, 21c, 23ai and 26ai | The same six-column projection on the admitted session. 26ai reports numeric major 23. | See the per-release execution record. |

See the [selector and native evidence matrix](legacy-selector-qualification.md) for individual releases and ADB scope. [Oracle 10g Release 1 SYS_CONTEXT](https://docs.oracle.com/cd/B13789_01/server.101/b10759/functions150.htm#sthref1809) · [Oracle 10g Release 2 SYS_CONTEXT](https://docs.oracle.com/cd/B19306_01/server.102/b14200/functions165.htm#i1038176) · [Oracle 21c SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/21/sqlrf/SYS_CONTEXT.html) · [Oracle 26ai SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/SYS_CONTEXT.html)


## Native 19c evidence

At 663485ef291730fc0eb10e3cad1c34875c6406ef, Go 1.27.4 and the released
V2 driver graph returned the same six fields through typed Read, borrowed
Rows and bounded JSON. The verified scopes were a 19.3.0.0.0 READ WRITE
primary CDB root and a 19.33.0.0.0 READ ONLY WITH APPLY physical standby CDB
root, each through the existing SYSDBA login. Oracle returned SQL NULL
for PROXY_USER on both. Both caller-owned connections closed. Retained proof
records equality and scope without recording authentication values.
