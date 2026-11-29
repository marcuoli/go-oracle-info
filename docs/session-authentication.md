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
| 9iR2, 10gR1/R2, 11gR1/R2, 12cR1/R2, 18c | Unsupported by this selector. No query. | Static release gate |
| 19c | One literal `SELECT` over SYS.DUAL with six explicit USERENV aliases. The caller admits the intended login, role and OPEN scope. | Static shape, exact values, SQL NULL, no row, duplicate and ownership fixtures. Native validation tracked separately. |
| 21c | Initial selector returns unsupported. No query. | Oracle 21c documentation lists the same attributes. |
| Early 23c and 23ai | Initial selector returns unsupported. No query. | The current 23 path redirected to the 26 reference, so it provides no independent earlier-release evidence. |
| 26ai | Initial selector returns unsupported, including editions reporting numeric major 23. No query. | Oracle 26ai documentation lists the same attributes. |

Oracle references checked 2026-11-29. [Oracle 21c SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/21/sqlrf/SYS_CONTEXT.html) · [Oracle 26ai SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/26/sqlrf/SYS_CONTEXT.html)


## Native 19c evidence

At 663485ef291730fc0eb10e3cad1c34875c6406ef, Go 1.27.4 and the released
V2 driver graph returned the same six fields through typed Read, borrowed
Rows and bounded JSON. The verified scopes were a 19.3.0.0.0 READ WRITE
primary CDB root and a 19.33.0.0.0 READ ONLY WITH APPLY physical standby CDB
root, each through the existing SYSDBA login. Oracle returned SQL NULL
for PROXY_USER on both. Both caller-owned connections closed. Retained proof
records equality and scope without recording authentication values.
