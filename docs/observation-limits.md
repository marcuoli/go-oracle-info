# Reading all visible cells and table scans

Use `rowset.UnlimitedRows` from go-oracle-session to opt out of the row
count cap on each layer that owns one.

* For connected cells use `catalog.ConnectedCells(rowset.UnlimitedRows, includeType)`
  or set `ConnectedCellsOptions.Limit` to the same constant. The SQL keeps
  the local instance and projection selected by the caller. Typed and JSON
  results use scope `connected_instance_visible_cells` and omit the sample
  limit. Finite requests still select the first 1 to 10,000 rows in source
  order by hash and path. Zero remains invalid.
* For table scans use `objects.ReadTableAccessStatsWithLimit(ctx, reader,
  request, rowset.UnlimitedRows)` or the corresponding statement, decode,
  cursor or JSON function ending in `WithLimit`. The query retains its PDB
  predicate and ordering. The original functions keep their 1,000-row guard
  and signatures. Limits from 1 through `rowset.MaxRows` read one extra row
  and reject overflow. Raw cursor callers check that sentinel themselves.
* Select the same row policy on the admitted reader or JSON transport.
  The client table-scan JSON method passes an explicit unlimited request to
  both layers. A lower transport bound still applies. Byte limits, schema
  checks, cancellation and cursor ownership remain in force. An incomplete
  result never qualifies as a successful observation.

## Applicability and evidence

| Source | 9.2, 10.1, 10.2, 11.1, 11.2 | 12.1, 12.2, 18 | 19.x | 21 | 23.x before 23.26 | 23.26.x (26ai) |
| --- | --- | --- | --- | --- | --- | --- |
| Connected cells | Unsupported | Capability required | Capability required | Capability required | Capability required | Capability required |
| Table scans | Unsupported | Unsupported | Serverless PDB | Unsupported | Unsupported | Serverless PDB |

For [V$CELL](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/sagug/using-v-cell-gv-cell-views-display-oracle-exadata-storage-server-identification.html)
use [ReadCellInventory](source-resolution.md) to select the layout automatically.
Raw single-statement callers verify visibility and CELL_TYPE capability. The compatibility SQL builder has no version input. Its caller
owns admission. The typed selector rejects unsupported numeric majors.
No local observation establishes cluster-wide inventory.

For [DBA_TABLE_ACCESS_STATS](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/scancount-tracking-views.html)
verify an OPEN Autonomous Serverless PDB and access to the dictionary view.
Oracle excludes maintained schemas. Scan counts are per reporting instance
since startup. Scope and login remain caller-owned.

[ROWNUM](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/ROWNUM-Pseudocolumn.html)
is omitted only for the explicit unlimited selection. Static matrix and
decoder tests cover these choices. Earlier finite reads do not qualify the
uncapped statements on a live database or establish driver coverage.
