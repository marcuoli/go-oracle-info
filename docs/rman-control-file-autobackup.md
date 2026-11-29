# Persistent RMAN control-file autobackup

The backup package selects the exact `CONTROLFILE AUTOBACKUP` row from V$RMAN_CONFIGURATION on an admitted OPEN non-CDB or CDB root session. The projection carries the setting name, SQL value, configuration row CON_ID and executing SOURCE_CON_ID. The name and executing container are bound. Non-CDB admits row CON_ID 0. CDB root admits row CON_ID 0 or 1. A row for another container cannot establish the setting for the admitted source.

The non-owning `ReadControlFileAutobackup` function requires the already established Oracle version and scope. `Client.ControlFileAutobackup` and its JSON companion obtain the numeric version from the existing handle. The caller establishes the open database and container before the call. The Rows variants transfer the real cursor. The JSON variants consume and close a separate cursor, enforce the budget and publish only a complete result. An empty result provides no affirmative evidence about connection scope or the effective setting.

A selected row carries the source's exact ON, OFF, SQL NULL or other text. A missing configuration row leaves the effective setting unknown. Competing rows fail validation. RMAN command defaults and recovery-catalog configuration remain separate from this local persistent row. The app can use established operator verification of effective RMAN configuration when needed. [Oracle RMAN CONFIGURE](https://docs.oracle.com/en/database/oracle/oracle-database/19/rcmrf/CONFIGURE.html) · [Oracle example showing the exact persistent setting name](https://www.oracle.com/technetwork/pt/articles/database-performance/alterando-configuracoes-rman-2851498-ptb.html)

## Release and scope evidence

| Oracle release | SDK selection policy | Runtime qualification |
| --- | --- | --- |
| 9iR2, 10gR1/R2, 11gR1/R2 | Outside this API's initial migration scope. Unsupported before the fact statement. | Unexecuted |
| 12cR1 | Numeric 12.1.0.2 or later 12.1 patch sets. Select all four aliases on non-CDB or CDB root. | Unexecuted |
| 12cR2 | Numeric 12.2.0.1 or later 12.2 patch sets. Same projection. | Unexecuted |
| 18c | Same projection for non-CDB and CDB root. | Unexecuted |
| 19c | Same projection for non-CDB and CDB root. | On 19.32.0.0.0 OPEN PRIMARY non-CDB, SQL*Plus and borrowed Go V2 cursor plus JSON each observed zero persisted rows. Go used the admitted normal account. CDB root and other 19c runtimes remain unexecuted. |
| 21c | CDB root only. | Unexecuted |
| Early 23ai | Outside this API's first admitted routes. | Unexecuted |
| Oracle 26ai | Observed 23.26 series and later updates within the numeric 23 family. CDB root only. A synthetic numeric major 26 is rejected. | On 23.26.1.0.0 OPEN PRIMARY CDB root, SQL*Plus and borrowed Go V2 cursor plus JSON each read a single explicit ON row with row CON_ID 0 and session CON_ID 1. Go used the admitted normal account. Other updates remain unexecuted. |
| Connected PDB | Unsupported. No container switch. | Unexecuted |

Oracle documents NAME, VALUE and CON_ID in the selected view from 12.1 through the admitted routes. SYS_CONTEXT supplies the executing container ID, including 0 on non-CDB. Oracle desupports non-CDB architecture beginning in 21c. The minimum patch sets are this fact's initial qualification policy. [Oracle 12.1](https://docs.oracle.com/database/121/REFRN/GUID-13D7B8D1-C7B7-43EC-B176-90CCB9A4D647.htm) · [Oracle 12.2](https://docs.oracle.com/en/database/oracle/oracle-database/12.2/refrn/V-RMAN_CONFIGURATION.html) · [Oracle 18c](https://docs.oracle.com/en/database/oracle/oracle-database/18/refrn/V-RMAN_CONFIGURATION.html) · [Oracle 19c](https://docs.oracle.com/en/database/oracle/oracle-database/19/refrn/V-RMAN_CONFIGURATION.html) · [Oracle 21c](https://docs.oracle.com/en/database/oracle/oracle-database/21/refrn/V-RMAN_CONFIGURATION.html) · [Oracle 26ai](https://docs.oracle.com/en/database/oracle/oracle-database/26/refrn/V-RMAN_CONFIGURATION.html) · [SYS_CONTEXT](https://docs.oracle.com/en/database/oracle/oracle-database/19/sqlrf/SYS_CONTEXT.html) · [21c architecture support](https://docs.oracle.com/en/database/oracle/oracle-database/21/upgrd/oracle-database-changes-deprecations-desupports.html)

The selector and fixture checks cover exact bound inputs, the row and source container distinction, malformed and competing rows, NULL and absent settings, failed and canceled reads, and borrowed and bounded result ownership. Fixture rows represent the documented shape. The two native checks used different stated scopes and closed their sessions before restoring the original stopped fixtures. Both checks executed read-only statements with the established fixture profiles.
