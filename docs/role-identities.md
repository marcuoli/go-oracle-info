# Role identity in the connected dictionary

Use `grants.ReadRoleIdentities` for a complete read from the caller's admitted
`SYS.DBA_ROLES`. The Statement, Decode, Rows and JSON companions share this
selection. Empty `Names` reads every role visible to that connection in its
current container. Supply exact names to limit the read. The selector binds
names with binary comparison and returns rows in dictionary name order.

| Column | Values retained |
| --- | --- |
| `ROLE` | Exact dictionary name |
| `ORACLE_MAINTAINED` | `Y`, `N` or SQL NULL |
| `COMMON` | `YES`, `NO` or SQL NULL |

`COMMON` belongs to the role. A grant's `COMMON` attribute describes the
grant's scope. SQL NULL is unknown, and an absent row does not establish that a
role is local. A successful empty result has zero visible rows in the admitted
scope. Read and JSON record completion only after validation. Decode preserves
the values and leaves completion to the caller. The existing RoleCatalog API
and its two-column result remain available.

## Release selection

The new API uses the existing catalog's maintenance-column gate because the
projection includes both flags. It accepts numeric 12.1.0.2 and later 12.1
patch sets, 12.2.0.1 and later 12.2 patch sets, and major 18, 19, 21 and 23.
Numeric 23 includes the 23.26 family used by 26ai. The input must establish the
12c patch level. The reader returns an unsupported result without SQL for
9.2, 10.1, 10.2, 11.1, 11.2, 12.1.0.1, unqualified 12c inputs and unreviewed
numeric families. Malformed inputs are invalid requests. Oracle documents
these flag spellings in [12.1](https://docs.oracle.com/database/121/REFRN/GUID-C8E5500E-A013-45D3-AEFB-2C9C0AC87EC7.htm),
[12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/DBA_ROLES.html),
[19c](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/DBA_ROLES.html) and
[26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/DBA_ROLES.html).

The scope is the connection's visible dictionary. The caller owns endpoint,
container, OPEN and privilege admission. Static tests cover selection and
decoding. They do not establish live Oracle, driver or application coverage.
