# Oracle database platform classification

`platform.Classify` combines already admitted Oracle observations and
source-bound inventory. It returns independent findings for database
service, hardware family and deployment. Each finding is known, unknown, or
in conflict. A conflict keeps the positive values and their source references
and leaves that finding's value unset. Confirmed Autonomous Database service
supports Exadata hardware family. The classifier resolves deployment separately.

Use an opaque target ID for the exact database endpoint or connected container.
The application admits the target, verifies freshness and correlates the live or
saved observations. Inventory records need that same exact ID and a non-secret
reference to the verified source. For OCI inventory, resolve the database to
its documented home, cluster and infrastructure records as applicable.
A cluster, appliance or site observed without a proven link to this database
supplies no target classification.

## Positive inventory evidence

| Verified inventory and kind | Service | Hardware family | Deployment |
| --- | --- | --- | --- |
| Site inventory explicitly verifies self-managed on-premises Exadata | Self-managed database | Exadata | On premises |
| Site inventory explicitly verifies a self-managed on-premises conventional system | Self-managed database | Conventional | On premises |
| OCI database home and linked `CloudVmCluster` and cloud Exadata infrastructure | Exadata Database Service | Exadata | Cloud |
| OCI database home and linked `VmCluster` and Exadata infrastructure | Exadata Database Service | Exadata | Cloud@Customer |
| OCI identifies the database as a Base Database Service resource | Base Database Service | Unknown | Cloud |
| Oracle appliance management or authoritative site inventory identifies an Exadata Database Machine, ODA or SuperCluster | Unknown | Exact documented machine family | Unknown |
| OCI `AutonomousDatabase` with `infrastructure_type=CLOUD` or `CLOUD_AT_CUSTOMER` | Autonomous Database | Exadata | Cloud or Cloud@Customer, respectively |
| OCI verifies `AutonomousDatabase` with absent or unrecognized infrastructure type | Autonomous Database | Exadata | Unknown |

`InventoryEvidence.Kind` is a normalized discriminator for the verified
record. The classifier checks its pairing with the source and retains rejection
reasons by input index. An arbitrary `DbSystem`, product display name, model
string, host OS, or equipment location alone leaves the affected findings
unknown. A rack in a customer data center can belong to Cloud@Customer.
An ADB inventory's deployment is independent of service workload,
serverless or dedicated configuration, and region.

## Database evidence

A complete `identity.CloudIdentityResult` with the reviewed source and scope,
the bound current user-PDB ID, an OPEN read mode and a documented raw
`CLOUD_SERVICE` value establishes Autonomous Database service. A complete
`identity.CloudServiceResult` with the same admitted lease's complete
`identity.PDBOpenModeResult` establishes the same service when the richer
identity is unavailable. The caller supplies the verified current container ID
for that lease.
`DWCS`, `OLTP` and `JDCS` are the admitted raw values. An empty result,
unsupported selection, SQL NULL, incomplete read, unrecognized value or
different container supplies no positive claim. [Cloud identity contract](autonomous-cloud-identity.md)

Each source that supports a confirmed Autonomous Database service also supplies
an Exadata family claim with the same source and reference, including when the
visible-cell count is zero. A service conflict supplies no derived hardware
claim. Direct hardware evidence remains eligible and can yield a hardware
conflict. Exact hardware model, deployment, cell visibility and per-file
storage placement each require their own evidence.
[Oracle Autonomous AI Database product and deployment options](https://www.oracle.com/autonomous-database/) · [Autonomous AI Database on Exadata Cloud@Customer](https://www.oracle.com/autonomous-database/autonomous-database-on-exadata-cloud-at-customer/)

Use the existing engineered-system metadata and capability selectors. Preserve
the selected `GV$` or instance-local `V$` scope and collect cell identity,
configuration and configuration-info independently when each is admitted.
The classifier returns their coverage separately. A completed empty cell
source therefore leaves the other sources' observed coverage intact.
A complete `VisibleCellCountResult` supplies the exact visible reporter-row
count, including zero. It gives no storage-type decision.

A fully retained cell identity observation from the selected
`SYS.GV_$CELL` or `SYS.V_$CELL` with exact `CELL_TYPE=EXADATA` supplies
database-visible Exadata storage evidence. Oracle also documents `BDSQL`.
The scoped typed datafile storage-hardware result can independently supply
positive storage evidence from a non-CDB or CDB root. Its source concerns
the connected instance and a disk group referenced by datafiles. These
observations leave the system family and cloud deployment independent.
SuperCluster M7/M8 also uses Exadata Storage Servers. Generic XML, a positive
or zero cell count alone, and ASM file placement leave the system family
unknown. [Oracle CELL_TYPE reference](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/sagug/using-v-cell-gv-cell-views-display-oracle-exadata-storage-server-identification.html) · [SuperCluster storage documentation](https://docs.oracle.com/cd/E58626_01/html/E58630/z40000fa165586.html) · [ASM source contract](redo-storage-asm.md)

## Existing source applicability

Classification performs no SQL, driver, host, inventory or cloud calls. It
reuses completed results under their existing release and scope checks.
The table records selector admission, independently of native qualification.
The versioned engineered-system selectors also require an admitted source
schema. Caller-supplied engineered reports from existing capability selectors
keep the documented view and visibility established during collection.

| Oracle numeric family | Cloud identity | Cloud service and OPEN mode | Versioned cell/config/count | Scoped ASM datafile storage |
| --- | --- | --- | --- | --- |
| 9.2, 10.1 | Unsupported | Unsupported | Unsupported | Unsupported |
| 10.2, 11.1, 11.2 | Unsupported | Unsupported | Unsupported | Existing non-CDB selector |
| 12.1, 12.2, 18 | Unsupported | Unsupported | Existing capability-selected APIs | Existing non-CDB/root selector |
| 19 | Existing 19.x OPEN ADB selector | Existing selectors | Existing capability-selected APIs | Existing non-CDB/root selector |
| 21 | Unsupported | Existing selectors | Existing capability-selected APIs | Existing non-CDB/root selector |
| 23c/23ai | Only numeric 23.26 for CloudIdentity | Existing numeric-23 selectors | Existing capability-selected APIs | Existing non-CDB/root selector |
| 26ai (numeric 23.26) | Existing OPEN ADB selector | Existing numeric-23 selectors | Existing capability-selected APIs | Existing non-CDB/root selector |

Focused tests use synthetic results shaped by the existing SDK contracts.
Native access, privileges, query behavior and Oracle release coverage remain
those in the source contracts. Inventory evidence remains usable across
release families when its same-target binding is verified.

Oracle references were checked on 2026-12-17. OCI Python SDK 2.195.0
documents positive cluster/resource kinds and `DbHome.vm_cluster_id`.
The `AutonomousDatabase.infrastructure_type` values `CLOUD` and
`CLOUD_AT_CUSTOMER` describe deployment. The SQL CloudIdentity infrastructure
field describes a different property. [CloudVmCluster](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.CloudVmCluster.html) · [VmCluster](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.VmCluster.html) · [DbHome](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.DbHome.html) · [AutonomousDatabase](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.AutonomousDatabase.html)

Oracle documents the distinct Exadata Machine and Cloud@Customer products,
OCI Base Database Service, and ODA system and database inventory commands.
An ODA management record must link its system and the database being classified.
[Exadata Database Machine](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/index.html) · [Exadata Cloud@Customer](https://docs.oracle.com/en/engineered-systems/exadata-cloud-at-customer/index.html) · [Oracle Base Database Service](https://docs.oracle.com/en-us/iaas/base-database/index.html) · [Generic DbSystem resource](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.DbSystem.html) · [ODA 19.28 command-line reference](https://docs.oracle.com/en/engineered-systems/oracle-database-appliance/19.28/cmtxn/oracle-database-appliance-command-line-interface2.html)
