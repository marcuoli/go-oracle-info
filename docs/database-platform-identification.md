# Database platform identification

`platform.Identify` composes [the platform classification](database-platform-classification.md)
with the current Autonomous PDB's infrastructure model, workload and region.
`platform.Classify`, its JSON fields and the typed Cloud Identity reader retain
their existing contracts.

| Finding | Evidence | Interpretation |
| --- | --- | --- |
| Service, hardware and management | The existing classifier and its admitted inputs | Preserve each finding and its claims, including conflicts |
| Deployment | Existing placement claims and admitted `V$PDBS.CLOUD_IDENTITY.INFRASTRUCTURE` | Record Cloud for exact `Serverless` and retain any conflicting placement claims |
| Autonomous model | `V$PDBS.CLOUD_IDENTITY.INFRASTRUCTURE` | `Serverless` and `Dedicated` identify the Autonomous infrastructure model |
| Workload | `V$PDBS.CLOUD_IDENTITY.SERVICE` | Preserve the admitted `ATP`, `ADW`, `AJD` or `APEX` workload code |
| Region | `V$PDBS.CLOUD_IDENTITY.REGION` | Preserve a well-formed region ID and enrich it on an exact catalog match |

After current OPEN PDB admission, an exact `Serverless` model supports a Cloud
placement claim even without region evidence. An explicit Cloud claim
corroborates it, and a different admitted placement produces Conflict with both
claims retained. Oracle offers `Dedicated` in public cloud and on Exadata
Cloud@Customer, so that model alone leaves deployment Generic. Service,
workload and region alone leave placement to the explicit claims. A catalog
hit identifies OCI as the source of the region details. An unlisted but well-formed ID remains an observation without
provider or location metadata. A region name, abbreviation, URL or IP address
is insufficient to establish a region ID. An unsupported or NULL model or
workload stays Generic. The original typed row retains all raw observations.

`platform.IsAutonomousService` recognizes the exact existing `DWCS`, `OLTP`
and `JDCS` tokens from `SYS_CONTEXT('USERENV','CLOUD_SERVICE')`. The token can
help establish Autonomous service on the admitted current OPEN PDB. Workload
is observed separately in Cloud Identity, so an `OLTP` token alone supplies no
workload.

## Replay

For a caller-verified same-target capture, preserve the non-secret target
binding, exact current session `CON_ID`, provenance and the following Cloud
Identity values. Other fields can be omitted from a sanitized replay.

| Required evidence | Recorded value |
| --- | --- |
| Source and scope | `V$PDBS.CLOUD_IDENTITY` and `open_current_pdb` |
| Completion and release | Successful complete read, with observed Oracle major 19 or 23 |
| Exact row and PDB | One row with the same canonical decimal `CON_ID` greater than 2 |
| Session admission | Captured OPEN mode and exact admitted cloud service token |
| Optional findings | Captured `INFRASTRUCTURE`, `SERVICE` and `REGION`, with SQL NULL preserved |

When reconstructing Cloud Identity provenance from a saved numeric version,
require a captured Oracle release in the 19.x or 23.26.x family. The major
value alone does not establish that an older capture used the supported
reader. Without that version or equivalent captured reader provenance, the
rich Cloud Identity findings remain Generic. Names, OCIDs, account, tenant
and network details never appear in
the identification result as derived Cloud Identity properties. The caller
still owns replay integrity and any inventory reference it retains.

## OCI regions

The embedded snapshot contains the Oracle Regions table from [Regions and
Availability Domains](https://docs.oracle.com/en-us/iaas/Content/General/Concepts/regions.htm).
It preserves the published ID, key, name, realm and location. It uses the
country portion of Oracle's location labels, including the explicit US region
names for entries where the location ends in a state code. The snapshot
records its source URL, capture time and source-byte digest. It covers only
that table. It does not enumerate private, dedicated or realm-specific
regions documented elsewhere, and it makes no claim about service
availability within any region.

`platform.LookupOCIRegion` accepts only an exact region ID. The library opens
no connections and performs no network lookups. This feature adds no Oracle
SQL. Source applicability and native qualification remain those of the
[existing Cloud Identity reader](autonomous-cloud-identity.md).

[Oracle Serverless tenancy details](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/autonomous-database-support-ocid.html) ·
[Oracle Dedicated tenancy details](https://docs.oracle.com/en/cloud/paas/autonomous-database/dedicated/adbaa/obtain-tenancy-details.html) ·
[Oracle Autonomous workload types](https://docs.oracle.com/en-us/iaas/autonomous-database-serverless/doc/about-autonomous-database-workloads.html)
