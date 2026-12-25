# OCI Compute host metadata from an admitted Oracle session

`platform.ReadOCIHostMetadata` is an opt-in observation of the host serving a
single caller-owned physical Oracle session. The caller must independently
admit the exact OPEN database, container and member, and explicitly allow
the two local metadata requests. Supply the observed numeric release,
`INSTANCE`, `CON_ID` (zero for non-CDB), and a valid reference. The block
checks the instance and container again before UTL_HTTP executes. Pass a
leased session or its affinity-preserving wrapper. Pool-wide routing does
not establish that affinity.

The existing `session.Exec` and native OUT bind contract executes one fixed
anonymous block, available for an exact application allowlist from
`platform.OCIHostMetadataStatement`. No resultset or native cursor is
created. Each successful output is a 1-based index into the fixed allowlists.
Region identifiers come from `LookupOCIRegion` and the VM shape allowlist is
exposed through `ValidOCIHostShape`. Publication requires both fields to
match exactly. The Oracle session returns neither response body nor error
message. Unknown, absent, or oversized strings retain Unavailable.

The block uses `SYS.UTL_HTTP` only. It performs GET on
`http://169.254.169.254/opc/v2/instance/canonicalRegionName` and, if the first
value matches the region allowlist,
`http://169.254.169.254/opc/v2/instance/shape`. The header is
`Authorization: Bearer Oracle`. A configured proxy prevents execution.
Redirects, cookies and persistent HTTP connections are disabled per request.
Each raw body is limited to 64 bytes with one lookahead byte. The reader uses
an eight-second context deadline or the earlier caller deadline. While in the
block, Oracle's per-transfer timeout is two seconds. This is an I/O timeout per
transfer, not an Oracle-side total execution limit. The block finalizes
opened HTTP handles and restores its two session settings. The caller should
retire the physical lease when the read returns an error, including a deadline,
a scope mismatch or a cleanup error. A driver cancellation can interrupt
server-side finalization.

Disabled and Unsupported are resolved before execution. Clean Oracle ACL or
privilege denials, and HTTP 401/403, are Denied. An unavailable executor,
configured proxy, unrecognized values, other HTTP status, or endpoint failure
produces Unavailable. Package resolution or driver/cleanup failures provide
only a safe SDK error, never the source message. An executing scope mismatch
produces Unavailable with a scope error. An observed host does not establish
database service type, database management, storage, topology, or RAC coverage.

## Source applicability and qualification

| Oracle numeric family | Selection | Exact-block native qualification |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2 | Unsupported before execution. This reader requires the documented 12c container context. | None |
| 12.1, 12.2 | Same UTL_HTTP APIs and INSTANCE/CON_ID context; selected only on explicit opt-in. | None |
| 18.x, 19.x, 21.x | Same block and bind shape. | Native SDK execution on an OPEN 19.21.0.0.0 PDB with the existing SYSDBA login observed both admitted fields on the executing member. Other releases, roles and member scopes were not exercised. |
| 23.x including numeric 23.26 (26ai) | Same block and bind shape. | None |
| Other or incomplete numeric evidence | Unsupported before execution. | None |

The application's admitted login requires existing package access, network
ACL and a working OCI v2 link-local endpoint. The SDK never changes grants,
database configuration or network routing. Static Go tests cover admission,
ownership, exact statement bindings and outcomes. The app's platform decision
and any native acceptance belong to that app.

Oracle references checked 2026-12-24 UTC:

- [OCI instance metadata v2](https://docs.oracle.com/en-us/iaas/Content/Compute/Tasks/gettingmetadata.htm)
- [OCI Compute VM shapes](https://docs.oracle.com/en-us/iaas/Content/Compute/References/computeshapes.htm)
- [12.1 UTL_HTTP](https://docs.oracle.com/database/121/ARPLS/u_http.htm)
  · [12.1 SYS_CONTEXT](https://docs.oracle.com/database/121/SQLRF/functions199.htm)
- [12.2 UTL_HTTP](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/arpls/UTL_HTTP.html)
  · [18 UTL_HTTP](https://docs.oracle.com/en/database/oracle/oracle-database/18/arpls/UTL_HTTP.html)
  · [19 UTL_HTTP](https://docs.oracle.com/en/database/oracle/oracle-database/19/arpls/UTL_HTTP.html)
  · [21 UTL_HTTP](https://docs.oracle.com/en/database/oracle/oracle-database/21/arpls/UTL_HTTP.html)
  · [26ai UTL_HTTP](https://docs.oracle.com/en/database/oracle/oracle-database/26/arpls/UTL_HTTP.html)
