# Effective session NLS and PDB memory components

## Effective session NLS

Use `database.ReadNLSSession` through the physical session whose behavior is
being observed. `NAME` and `VALUE` come from `NLS_SESSION_PARAMETERS`.
The read preserves SQL NULL and exact text, including punctuation in number
formats. Its provenance identifies `executing_session_effective_nls_values`.
A complete empty result means no rows were visible in that session. The
consumer decides whether this observation is comparable to another session.
Keep it separate from instance and database NLS, initialization parameters
and SPFILE settings.

## PDB memory components

`containers.ReadResourceComponentUsage` reads `BUFFER_CACHE_BYTES` and
`SHARED_POOL_BYTES` from `GV$RSRC_PDB` with the same admitted visibility
scopes and identity columns as `ReadResourceUsage`. These are current usage
gauges in bytes for the reported container and member. They do not establish
the instance-wide cache allocation, guaranteed process limits or installed
capacity. Retain `INST_ID`, `CON_ID` and `SOURCE_CON_ID`. A root read
describes the rows visible from that root. Keep rows and NULL values separate
by container and reporting instance. The existing `SGA_BYTES` and
`PGA_BYTES` API and projection retain their original definitions.

Both readers provide Statement, Decode, Rows and JSON companions. Decode
validates the complete supplied shape without claiming transport completion.
Borrowed cursors retain caller ownership. Read and JSON publish complete
results only after successful validation. Readers use Oracle sessions already
admitted by their callers and do not change sessions or containers.

## Release and scope matrix

| Numeric Oracle release | Session NLS selection | PDB component usage selection |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | NAME and VALUE | Unsupported before SQL |
| 12.1 | NAME and VALUE | Unsupported before SQL |
| 12.2.0.1 and later 12.2 patch levels, 18, 19, 21, 23 and 23.26 (26ai) | NAME and VALUE | Both gauges in admitted root or current-container scope |

Malformed or unknown release families are unsupported. The PDB selector
requires an observed 12.2 patch level for that family. Oracle documents the
session view in the [9i Globalization Support Guide](https://docs.oracle.com/cd/B10501_01/server.920/a96529/ch3.htm)
and [26ai Reference](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/NLS_SESSION_PARAMETERS.html).
The component coverage uses the [12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-RSRC_PDB.html),
[19c](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-RSRC_PDB.html)
and [26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-RSRC_PDB.html)
view definitions and the established Resource Manager visibility contract.

Static tests verify selection, scoped decoding and cursor behavior. Those
tests do not establish new live database or driver qualification.
