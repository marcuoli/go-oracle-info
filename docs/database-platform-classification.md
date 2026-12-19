# Oracle database platform classification

`platform.Classify` resolves four questions for a single admitted database
endpoint. **Service** identifies the database offering. **Hardware** identifies
the database system family. **Deployment** identifies the infrastructure
placement. **Management** describes who operates the database service.
Each answer needs evidence for that question.

| Finding state | Value | How to use the result |
| --- | --- | --- |
| `known` | Specific classification | Inspect the supporting claims and their references. |
| `generic` | `generic` | No accepted claim for this dimension. Display **Generic**. |
| `conflict` | Omitted | Keep the contradictory claims for review. |

Generic alone establishes neither conventional hardware nor customer
management. For example, SQL NULL for the session cloud marker and zero
visible cells, with no inventory, produce **Generic** for all four fields.
An OPEN Autonomous PDB with a verified workload can identify service, family
and management while deployment remains **Generic**.

```go
c := platform.Classify(observations)
customerManaged := c.Management.State == platform.Known &&
    c.Management.Value == platform.ManagementCustomer
```

A management finding describes the operating model. Callers separately
verify account privileges, container scope, feature availability and who
performs a specific task. A co-managed service can give customers control
of database software maintenance while Oracle manages physical infrastructure.

Use an opaque target ID for the exact database endpoint or connected container.
The application admits the target, verifies freshness and correlates the live or
saved observations. Inventory records need that same exact ID and a non-secret
reference to the verified source. For OCI inventory, resolve the database to
its documented home, cluster and infrastructure records as applicable.
A cluster, appliance or site observed without a proven link to this database
supplies no target classification.

## Positive inventory evidence

| Verified input bound to this database | Service | Hardware | Deployment | Management |
| --- | --- | --- | --- | --- |
| Site attests to customer operation on conventional equipment | Generic | Conventional | On premises | Customer-managed |
| Site attests to customer operation on Exadata | Generic | Exadata | On premises | Customer-managed |
| Appliance or site identifies an Exadata Database Machine, ODA or SuperCluster only | Generic | Identified family | Generic | Generic |
| OCI database home linked to a cloud Exadata VM cluster | Exadata Database Service | Exadata | Cloud | Co-managed |
| OCI database home linked to a Cloud@Customer Exadata VM cluster | Exadata Database Service | Exadata | Cloud@Customer | Co-managed |
| OCI Base Database Service resource alone | Base Database Service | Generic | Generic | Co-managed |
| Base Database Service with independently verified placement | Base Database Service | Generic | Cloud or Cloud@Customer as verified | Co-managed |
| Verified Autonomous Database workload or resource alone | Autonomous Database | Exadata | Generic | Oracle-managed |
| Autonomous Database with verified infrastructure type | Autonomous Database | Exadata | Cloud or Cloud@Customer as verified | Oracle-managed |

For Base Database Service, use `InventoryBaseDatabase` when only the service
is verified. Use `InventoryBaseDatabaseCloud` or
`InventoryBaseDatabaseCloudAtCustomer` only after checking placement.
For Autonomous Database, use `InventoryAutonomousDatabase` when the
infrastructure type is absent or unrecognized. Use `InventoryAutonomousCloud`
or `InventoryAutonomousCloudAtCustomer` for the corresponding verified type.
A site record identifying the operator requires a separate attestation.
An appliance record alone supplies no such attestation.

`InventoryEvidence.Kind` is a normalized discriminator for the verified
record. The classifier checks its pairing with the source and retains rejection
reasons by input index. An arbitrary `DbSystem`, product display name, model
string, host OS, or equipment location alone leaves the affected findings
at Generic. A rack in a customer data center can belong to Cloud@Customer.
An ADB inventory's deployment is independent of service workload,
serverless or dedicated configuration, and region.

[Platform identification](database-platform-identification.md) exposes these
independent Cloud Identity findings and an offline OCI region lookup.

## Management and compatibility

`oracle_managed`, `co_managed` and `customer_managed` are the SDK's
categories for service operations. Management carries the reference of each
admitted source. Two service claims can disagree over the offering but agree
on co-management. Conflicting management claims never give a positive answer.

Oracle sources reviewed on 2026-12-17 include the following.

- [Autonomous Database operations](https://docs.oracle.com/en/cloud/paas/autonomous-database/serverless/adbsb/autonomous-intro-adb.html) include provisioning, backup, patching and upgrades.
- [Exadata Database Service on Dedicated Infrastructure](https://docs.oracle.com/en-us/iaas/exadatacloud/doc/exa-service-desc.html) divides infrastructure and guest software maintenance.
- [Exadata Cloud@Customer responsibilities](https://docs.oracle.com/en/engineered-systems/exadata-cloud-at-customer/ecccm/ecc-secguide.html) distinguish the jointly managed service from a site-owned appliance.
- [Base Database Service](https://www.oracle.com/database/base-database-service/) provides lifecycle automation in multiple placements. The [database update guide](https://docs.oracle.com/en/cloud/paas/base-database/guide/db-update.html) describes customer control over updates.

When upgrading from v0.85.1, handle the new `management` field and use keyed
struct literals. Earlier records can have state `unknown` and no management
field. Preserve those records as captured. `Unknown` and `ServiceSelfManaged`
remain available for decoding historical data. New classifications use Generic
for missing claims and report a site attestation under management. A bare Base
Database Service record no longer assigns Cloud automatically. Clients must
check `State == Known` before using a finding as proof.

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
at Generic. [Oracle CELL_TYPE reference](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/sagug/using-v-cell-gv-cell-views-display-oracle-exadata-storage-server-identification.html) · [SuperCluster storage documentation](https://docs.oracle.com/cd/E58626_01/html/E58630/z40000fa165586.html) · [ASM source contract](redo-storage-asm.md)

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

### Qualification scope

Read-only checks on 2026-12-17 used authenticated, OPEN sessions with
independently matched database and container identities. Autonomous PDBs on
19.33.0.1.0 and 23.26.4.1.0 returned Autonomous Database, Exadata, Generic
deployment and Oracle-managed. The service and Cloud Identity observations
agreed. A 19.3.0.0.0 PDB, a 19.3.0.0.0 primary root and a 19.33.0.0.0
physical standby root (READ ONLY WITH APPLY) returned Generic on all four
dimensions. Each had a SQL NULL cloud marker and no external inventory.
All six session observations had zero visible cells.

These checks qualify the observed paths only. Unit tests cover explicit
site, appliance and OCI resource bindings, conflicting sources and legacy JSON.
The inventory mappings have no dependency on a particular database release.
They require a verified link to the same target.

Oracle references were checked on 2026-12-17. OCI Python SDK 2.195.0
documents positive cluster/resource kinds and `DbHome.vm_cluster_id`.
The `AutonomousDatabase.infrastructure_type` values `CLOUD` and
`CLOUD_AT_CUSTOMER` describe deployment. The SQL CloudIdentity infrastructure
field describes a different property. [CloudVmCluster](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.CloudVmCluster.html) · [VmCluster](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.VmCluster.html) · [DbHome](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.DbHome.html) · [AutonomousDatabase](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.AutonomousDatabase.html)

Oracle documents the distinct Exadata Machine and Cloud@Customer products,
OCI Base Database Service, and ODA system and database inventory commands.
An ODA management record must link its system and the database being classified.
[Exadata Database Machine](https://docs.oracle.com/en/engineered-systems/exadata-database-machine/index.html) · [Exadata Cloud@Customer](https://docs.oracle.com/en/engineered-systems/exadata-cloud-at-customer/index.html) · [Oracle Base Database Service](https://docs.oracle.com/en-us/iaas/base-database/index.html) · [Generic DbSystem resource](https://docs.oracle.com/en-us/iaas/tools/python/latest/api/database/models/oci.database.models.DbSystem.html) · [ODA 19.28 command-line reference](https://docs.oracle.com/en/engineered-systems/oracle-database-appliance/19.28/cmtxn/oracle-database-appliance-command-line-interface2.html)
