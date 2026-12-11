# Exact-owner Oracle object status details

`objects.ReadObjectStatusDetails` reads `DBA_OBJECTS` on an admitted
connected-container session. Supply the observed numeric version, one exact
owner, and a statement reference. The caller chooses the connection, container,
owner and collection budget. The statement binds the owner and uses binary
comparison for the two fixed Oracle values `INVALID` and `N/A`.

Each row retains the owner, object type, object name, nullable subobject name,
raw status, and civil creation and last-DDL dates. The date labels use the
existing invalid-details format and have no timezone field. The reader
preserves repeated object names and subobject identity. The existing
invalid-only and grouped-count APIs stay as released.

The typed reader, borrowed native cursor, and bounded JSON use the same
statement. A completed empty result describes this owner in this connection's
dictionary visibility. Query denial, unsupported Oracle versions, and
malformed or canceled results remain distinct.

| Numeric Oracle families | Oracle reference shape | Qualification |
| --- | --- | --- |
| 9.2, 10.1, 10.2, 11.1, 11.2, 12.1 and 12.2 | Both literal status values and all seven columns are present. | Static selector and fixture tests. |
| 18, 19, 21 and 23 including numeric 23.26 (26ai) | Same connected-container projection. | Static selector and fixture tests. |
| Other numeric or unverified input | Unsupported before querying. | Rejection tests. |

Oracle's DBA_OBJECTS reference uses the ALL_OBJECTS column layout. DBA views
require appropriate dictionary privileges, and results reflect the admitted
container. This preview used recorded Oracle definitions and local fixtures.
Native qualification remains open.

Checked Oracle references on December 10, 2026. [9.2](https://docs.oracle.com/cd/B10501_01/server.920/a96536/ch290.htm#1297575) · [12.1](https://docs.oracle.com/database/121/REFRN/GUID-AA6DEF8B-F04F-482A-8440-DBCB18F6C976.htm) · [19c](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/ALL_OBJECTS.html) · [26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/ALL_OBJECTS.html)
