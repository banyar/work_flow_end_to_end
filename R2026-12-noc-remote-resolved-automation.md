# NOC Remote Resolved Automation (NOC-AUTO)

## 1. Overview

**Feature Name:** NOC Ticket Auto-Processing with Remote Resolve
**Feature Code:** NOC-AUTO (acceptance criteria RT-NOC-AUTO-AC01 to AC50)
**Component:** [RT External API (noc_automation)](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tree/noc-remote-resolved-automation) [tag `1.2.6-rc.1`](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tags/1.2.6-rc.1), RT Util (remote-resolved-queue-transfer), RT Data Core, Pipeline Report
**Feature Area:** NOC ticket handling, Remote Resolve, 2.4 GHz channel optimization (BCS), Transaction Log and daily report
**Change Type:** New feature
**Affected Queues:** Network Operation Center (NOC), Customer Support, LANOps, Passive-Infra, Level2-SbS-Commander
**Epic:** Redmine #22947 (Stories #22949 to #22959)
**PRD:** [NOC Ticket Auto-Processing PRD](/en/products/rt/requirements/noc-ticket-automation-prd)
**Detail Reference:** [Rules, contracts and comment texts](/en/products/rt/requirements/noc-ticket-automation-detail-reference)

### 1.1 Purpose

When a ticket is assigned to the NOC queue, the automation checks it, collects the CPE and network data, applies the agreed troubleshooting rules and acts on the result. It moves the ticket to the right queue with the right fields and comment, or it remotely resolves the ticket and starts 2.4 GHz channel optimization (BCS) for the customer's CPE.

Before this release, a NOC engineer collected the CPE data by hand from several systems, applied the rules, uploaded a CSV through Cloud Share and then resolved or transferred the ticket in RT. The scheduled job ran every 2 hours. This release removes those manual steps and processes each ticket when it reaches the NOC.

The goal is a Remote Resolve MTTR under 5 minutes. No ticket may be dropped silently: every ticket gets a record, and tickets the automation cannot finish are listed for manual follow-up.

## 2. Business Context

### 2.1 Who Uses It

| User | What changes for them |
|---|---|
| NOC engineers | Routine tickets are handled automatically. Routed tickets arrive with the findings in the comment. |
| NOC Manager | Every decision is recorded. The daily report lists the tickets that need a person (Manual Check). |
| Customer Support, LANOps, Passive-Infra, Level2-SbS-Commander | Receive tickets already routed with the reason. |
| Customers | Faster resolution and an optimized Wi-Fi channel after Remote Resolve. |

### 2.2 Non-Functional Constraint

RT is already under heavy load. The automation runs **outside the RT framework** (the RT application and its database). It reads RT data and writes ticket updates through RT REST2. The flow is asynchronous: the decision is delivered through Kafka, and the RT update runs in a separate worker (RT Util).

## 3. Scope

### 3.1 In Scope

- Automatic trigger when a ticket is assigned to the NOC queue
- Eligibility checks and the 24-hour duplicate check
- CPE and network data retrieval from Node-RED
- Decision rules held in the Workflow Engine: Network Good first, then Category Type
- RT ticket update: queue, status, custom fields and comment
- Remote Resolve and 2.4 GHz channel optimization (BCS) through CPEMS / Peppermint
- Event delivery to RT Util through Kafka
- Manual Check handling when the automation cannot finish a ticket
- Transaction Log and daily report

### 3.2 Out of Scope

- Scheduled retry worker for failed calls and publishes (the code exists but is turned off with `RETRY_WORKER_ENABLED=false`; follow-up release)
- Marking Manual Check tickets in RT, for example by moving them to Pending (needs a ticket life-cycle review)
- 5 GHz channel optimization
- A scheduled job for tickets that have a decision but stay in the NOC queue

## 4. Solution Design

### 4.1 Components

| Component | Repository | Role |
|---|---|---|
| RT Web UI | rt_web_ui | Calls the automation when a ticket is assigned to the NOC. |
| RT External API | [noc_automation](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tree/noc-remote-resolved-automation) · [tag `1.2.6-rc.1`](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tags/1.2.6-rc.1) | Receives the request, checks eligibility, calls Node-RED, runs the Workflow Engine, publishes the decision to Kafka. Also hosts the BCS webhook, the sweepers and the report API. |
| RT Util | remote-resolved-queue-transfer | Consumes the decision from Kafka, decides the ticket status, starts BCS and updates the ticket in RT. |
| RT Data Core | rtdatacore | Shared library for the `pipeline_runs` and `pipeline_run_events` tables (the Transaction Log). |
| Pipeline Report | pipeline_report | Daily report and in-progress view built on the Transaction Log. |
| Node-RED / SbS Metrics | (external, #21503) | Returns the CPE, ONU, OLT and usage data the rules need. |
| Peppermint (CPEMS) | (external, #22497) | Runs the BCS job and reports the result by webhook. |

### 4.2 Pipeline States

Every request creates one run in `pipeline_runs`. Each step is added to `pipeline_run_events`. Together they form the Transaction Log.

| Stage | States |
|---|---|
| Intake | `RECEIVED`, `NOT_ELIGIBLE`, `ALREADY_PROCESSED`, `API_UNREACHABLE` (RT Web UI could not reach the RT External API; the request was kept and recorded later) |
| Data and decision | `FETCHING_CPE_STATUS`, `CPE_NOT_FOUND`, `WORKFLOW_EVALUATED` |
| Delivery | `PUBLISHED` |
| RT Util | `CONSUMED`, `CONSUME_VALIDATION_FAILED`, `BCS_UPDATING`, `RT_UPDATING`, `SKIPPED`, `RT_UPDATE_FAILED` |
| Completed | `TICKET_COMPLETED`, `FULLY_COMPLETED` |
| Failed | `FAILED_PERMANENT` |

### 4.3 Reference Pages

Four HTML pages explain the system design, the state flow, the workflow engine and the Transaction Log tables in more detail. Each has a Burmese / English toggle at the top. All are checked against the released code.

**How to open:** click the link to download the file, then open the downloaded file in a browser (Chrome / Firefox).

**Note:** only members of the Developers group (signed in) can download the files.

| Page | What it shows | Read it when you need to |
|---|---|---|
| [NOC Remote Resolve System Design v2](/oapp/noc_remote_resolve_system_design.htm) | What each system does, and whom it calls, from the moment an RT ticket reaches the NOC queue until the ticket is updated | Understand how the systems connect before reading the details |
| [NOC Remote Resolve Flow v3](/oapp/noc_remote_resolve_state_flow.htm) | How a ticket moves through the components and states | Follow a ticket from RT to the final state |
| [NOC Workflow Engine Flow](/oapp/noc_workflow_engine.htm) | How the workflow engine decides, from the CPE data, which queue the ticket goes to and which fields change (generated from the JSON in workflow_engine_configs/) | Find out why a ticket was sent to a queue |
| [NOC Remote Resolve Automation Database Schema](/oapp/pipeline_db_schema.htm) | The Transaction Log tables, and what each step writes to them | Read or query a run in the database |

## Workflow Engine Config Files
### main.json
```
{
    "workflow_engine_version": 1,
    "updated_at": "2026-10-15",
    "workflows": {
        "network_good_workflow": {
            "enabled": true
        },
        "category_type_workflow": {
            "enabled": true
        }
    },
    "onu_error_mapping": {
        "4001": "cpe_id parameter is required",
        "4002": "cpe_id must be alphanumeric (A-Z, 0-9)",
        "4003": "CPE ID not found",
        "4004": "ONU mapping not found for CID",
        "2001": "CA1 link status job unavailable",
        "2002": "OLT status job unavailable",
        "2003": "Uplink (CA2) status job unavailable",
        "2004": "Uplink box status job unavailable",
        "2005": "CPE status job unavailable",
        "2006": "No data available for this check",
        "2007": "No data available for this check",
        "2008": "No data available for this check",
        "2009": "ONU on/off check unavailable",
        "2010": "BIP8 error-rate check unavailable",
        "2011": "Port-loss check unavailable",
        "2012": "Data source error",
        "5001": "CPE/ONU lookup timed out",
        "5002": "Internal server error"
    },
    "onu_error_event": {
        "queue": "Network Operation Center (NOC)",
        "comment": "",
        "suspected_area_of_issue": "Customer Site",
        "root_cause_category": "Customer-ONU"
    },
    "ticket_eligible_criterias": {
        "already_processed": {
            "time_window_within": {
                "time_window_threshold": 24,
                "time_window_unit": "hours"
            }
        },
        "rules": [
            {
                "name": "CPE & Local Service ID included",
                "enabled": true,
                "condition": {
                    "and": [
                        {
                            "field": "custom_fields.cpe_id",
                            "operator": "IS_NOT_EMPTY"
                        },
                        {
                            "field": "custom_fields.local_service_id",
                            "operator": "IS_NOT_EMPTY"
                        }
                    ]
                },
                "fail_event": "cpe_or_local_service_id_missing",
                "fail_reason": "CPE or Local Service ID missing"
            },
            {
                "name": "OPI Site Code empty",
                "enabled": true,
                "condition": {
                    "field": "custom_fields.opi_site_code",
                    "operator": "IS_EMPTY"
                },
                "fail_event": "opi_site_code_present",
                "fail_reason": "OPI Site Code has Value"
            },
            {
                "name": "Service Type eligible",
                "enabled": true,
                "condition": {
                    "field": "custom_fields.service_type",
                    "operator": "IN",
                    "value": [
                        "MNet",
                        "MNet Plus",
                        "G2 Net",
                        "G2 Plus"
                    ]
                },
                "fail_event": "service_type_not_eligible",
                "fail_reason": "Service Type is not eligible"
            },
            {
                "name": "Ticket Status eligible",
                "enabled": true,
                "condition": {
                    "field": "status",
                    "operator": "MATCHES",
                    "value": "(?i)^(new|in_progress|re-?open(-\\d+)?)$"
                },
                "fail_event": "ticket_status_not_eligible",
                "fail_reason": "Ticket status not eligible"
            }
        ]
    }
}
```
### network_good_workflow.json
```
{
    "workflow_version": 1.0,
    "updated_at": "2026-10-15",
    "onu_data_mapping": {
        "OLTStatus": {
            "datasource_path": "olt.status",
            "api_error_enabled": true
        },
        "CA1Status": {
            "datasource_path": "ca1.status",
            "api_error_enabled": true
        },
        "UplinkStatus": {
            "datasource_path": "uplink.status",
            "api_error_enabled": true
        },
        "CPEStatus": {
            "datasource_path": "cpe.status",
            "api_error_enabled": true
        },
        "ONUState": {
            "datasource_path": "onu.phase_state",
            "api_error_enabled": false
        },
        "IsOnuOnOff": {
            "datasource_path": "onu.is_onu_on_off",
            "api_error_enabled": true
        },
        "IsPortLoss": {
            "datasource_path": "onu.is_port_loss",
            "api_error_enabled": true
        },
        "IsBIP8Error": {
            "datasource_path": "onu.is_bip8_error",
            "api_error_enabled": true
        },
        "IsEpcOutage": {
            "datasource_path": "onu.is_epc_outage",
            "api_error_enabled": true
        },
        "IsLowDbm": {
            "datasource_path": "onu.is_low_dbm",
            "api_error_enabled": false
        },
        "IsSwapOnu": {
            "datasource_path": "onu.is_swap_onu",
            "api_error_enabled": true
        },
        "IsLineProfileMismatch": {
            "datasource_path": "onu.profile.is_line_profile_mismatch",
            "api_error_enabled": false
        },
        "RXPower": {
            "datasource_path": "onu.rx_power",
            "api_error_enabled": true
        }
    },
    "decision_rules": [
        {
            "name": "OLT Status Offline",
            "enabled": true,
            "condition": {
                "field": "OLTStatus",
                "operator": "EQUALS",
                "value": "offline"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "suspected_area_of_issue": "Access Network-Active",
                "root_cause_category": "Infra-Access OLT",
                "comment": "Dear CS, OLT is down at the site. Please explain the site-down issue to the customer. We will recheck after site restoration. Thanks.",
                "ticket_problem": "Site Down/ Maintenance Activity Impacted",
                "root_cause": "Site Down"
            }
        },
        {
            "name": "CA1 Status Broken",
            "enabled": true,
            "condition": {
                "field": "CA1Status",
                "operator": "EQUALS",
                "value": "broken"
            },
            "event": {
                "queue": "Passive-Infra",
                "suspected_area_of_issue": "Access Network-Passive",
                "root_cause_category": "Infra-Access Splitter",
                "comment": "Dear All, Customer ONU is under an uplink Passive-Infra down area. Please explain the site-down issue to the customer. We will recheck after site restoration. Thanks.",
                "ticket_problem": "Site Down/ Maintenance Activity Impacted"
            }
        },
        {
            "name": "CA1 Status Low Signal",
            "enabled": true,
            "condition": {
                "field": "CA1Status",
                "operator": "EQUALS",
                "value": "low signal"
            },
            "event": {
                "queue": "Passive-Infra",
                "suspected_area_of_issue": "Access Network-Passive",
                "root_cause_category": "Infra-Access Splitter",
                "comment": "Dear All, Customer ONU is under an uplink Passive-Infra high-dBm area. Please explain the issue to the customer. We will recheck after the issue is fixed. Thanks.",
                "ticket_problem": "Site Down/ Maintenance Activity Impacted"
            }
        },
        {
            "name": "Uplink Status Broken",
            "enabled": true,
            "condition": {
                "field": "UplinkStatus",
                "operator": "EQUALS",
                "value": "broken"
            },
            "event": {
                "queue": "Passive-Infra",
                "suspected_area_of_issue": "Access Network-Passive",
                "root_cause_category": "Infra-Access Splitter",
                "comment": "Dear All, Customer ONU is under an uplink Passive-Infra down area. Please explain the site-down issue to the customer. We will recheck after site restoration. Thanks.",
                "ticket_problem": "Site Down/ Maintenance Activity Impacted"
            }
        },
        {
            "name": "Uplink Status Low Signal",
            "enabled": true,
            "condition": {
                "field": "UplinkStatus",
                "operator": "EQUALS",
                "value": "low signal"
            },
            "event": {
                "queue": "Passive-Infra",
                "suspected_area_of_issue": "Access Network-Passive",
                "root_cause_category": "Infra-Access Splitter",
                "comment": "Dear All, Customer ONU is under an uplink Passive-Infra high-dBm area. Please explain the issue to the customer. We will recheck after the issue is fixed. Thanks.",
                "ticket_problem": "Site Down/ Maintenance Activity Impacted"
            }
        },
        {
            "name": "ONU On/Off",
            "enabled": true,
            "condition": {
                "field": "IsOnuOnOff",
                "operator": "IS_TRUE"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, Customer's ONU has gone online/offline over 20 times on average in the last 3 days. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU"
            }
        },
        {
            "name": "Port Loss",
            "enabled": true,
            "condition": {
                "field": "IsPortLoss",
                "operator": "IS_TRUE"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, Customer's ONU has reported over 20 PortLoss events on average in the last 3 days. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU"
            }
        },
        {
            "name": "BIP8 Error",
            "enabled": true,
            "condition": {
                "field": "IsBIP8Error",
                "operator": "IS_TRUE"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, Customer's ONU has reported over 20 BIP8 events on average in the last 3 days. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU"
            }
        },
        {
            "name": "Line Profile Mismatch",
            "enabled": true,
            "condition": {
                "field": "IsLineProfileMismatch",
                "operator": "IS_TRUE"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, this customer CPE's plan is wrong (No Internet or Suspend or MN_Default_3.00 Mbps or N/A) in OLT.We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE"
            }
        },
        {
            "name": "EPC Outage",
            "enabled": true,
            "condition": {
                "and": [
                    {
                        "field": "ONUState",
                        "operator": "NOT_EQUALS",
                        "value": "working"
                    },
                    {
                        "field": "IsEpcOutage",
                        "operator": "IS_TRUE"
                    }
                ]
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, Customer's ONU and CPE has been offline for under 12 hours. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU"
            }
        },
        {
            "name": "ONU Down",
            "enabled": true,
            "condition": {
                "and": [
                    {
                        "field": "ONUState",
                        "operator": "NOT_EQUALS",
                        "value": "working"
                    },
                    {
                        "field": "IsEpcOutage",
                        "operator": "IS_FALSE"
                    }
                ]
            },
            "event": {
                "queue": "LANOps",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU",
                "comment": "Dear All, Customer's ONU and CPE has been offline for over 12 hours. Please check the customer onsite details (Fiber Cable , PatchCord, LAN Cable). Thanks.",
                "ticket_problem": "No Internet Connection"
            }
        },
        {
            "name": "ONU Low Dbm",
            "enabled": true,
            "condition": {
                "and": [
                    {
                        "field": "ONUState",
                        "operator": "EQUALS",
                        "value": "working"
                    },
                    {
                        "field": "IsLowDbm",
                        "operator": "IS_TRUE"
                    }
                ]
            },
            "event": {
                "queue": "LANOps",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU",
                "comment": "Dear All, The ONU RX power is outside the acceptable range of -27 to -8 dBm. Please check the fiber cable, patch cord. Thanks.",
                "ticket_problem": "Unstable Connection"
            }
        },
        {
            "name": "Swap ONU",
            "enabled": true,
            "condition": {
                "and": [
                    {
                        "field": "ONUState",
                        "operator": "EQUALS",
                        "value": "working"
                    },
                    {
                        "field": "IsSwapOnu",
                        "operator": "IS_TRUE"
                    }
                ]
            },
            "event": {
                "queue": "LANOps",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU",
                "comment": "Dear All, ONU parameters (TX, Bias, Voltage, or Temperature) are out of range. Please arrange an onsite check for fiber quality and ONU/CPE devices. Thanks.",
                "ticket_problem": "Unstable Connection",
                "root_cause": "Swap ONU"
            }
        },
        {
            "name": "CPE Down",
            "enabled": true,
            "condition": {
                "and": [
                    {
                        "field": "ONUState",
                        "operator": "EQUALS",
                        "value": "working"
                    },
                    {
                        "field": "CPEStatus",
                        "operator": "EQUALS",
                        "value": "down"
                    }
                ]
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, Customer's ONU is online, but the CPE is offline. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-ONU"
            }
        }
    ]
}
```
## category_type_workflow.json
```
{
    "workflow_version": 1.0,
    "updated_at": "2026-10-15",
    "onu_data_mapping": {
        "IsUsageOverGB": {
            "datasource_path": "onu.is_usage_over_gb",
            "api_error_enabled": true
        }
    },
    "ticket_data_mapping": {
        "Program": {
            "datasource_path": "ticket.customField.program"
        },
        "TicketProblem": {
            "datasource_path": "ticket.customField.ticket_problem"
        },
        "Tags": {
            "datasource_path": "ticket.customField.tags"
        },
        "RootCause": {
            "datasource_path": "ticket.customField.root_cause"
        },
        "PlanStartDate": {
            "datasource_path": "ticket.customField.plan_start_date"
        }
    },
    "final_action": {
        "event": {
            "queue": "Customer Support",
            "suspected_area_of_issue": "Customer Site",
            "root_cause_category": "Customer-ONU",
            "service_root_cause": "Remote Resolve",
            "root_cause": "Remote Resolve",
            "comment": "Dear CS, Customer's ONU and CPE results are good. We will proceed with remote resolution. Thanks.",
            "resolution_description": "NOC Remote Resolve"
        }
    },
    "decision_rules": [
        {
            "name": "Remote Resolve within 14 days",
            "enabled": true,
            "condition": {
                "type": "historical_ticket_match",
                "lookup_custom_field": "Local Service ID",
                "time_window_within": {
                    "time_window_threshold": 14,
                    "time_window_unit": "days"
                },
                "where": {
                    "and": [
                        {
                            "or": [
                                {
                                    "lookup_custom_field": "Root Cause",
                                    "operator": "EQUALS",
                                    "value": "Remote Resolve",
                                    "custom_field_state": "oldValueOrNewValue"
                                },
                                {
                                    "lookup_custom_field": "Service Root Cause",
                                    "operator": "EQUALS",
                                    "value": "Remote Resolve",
                                    "custom_field_state": "oldValueOrNewValue"
                                }
                            ]
                        },
                        {
                            "lookup_custom_field": "Root Cause Category",
                            "operator": "EQUALS",
                            "value": "Customer-ONU",
                            "custom_field_state": "newValue"
                        }
                    ]
                }
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE",
                "comment": "Dear All, Customer's Local Service ID was remotely resolved within the last {RemoteResolveTimeWindow} days. We will check and transfer the ticket to the relevant queue. Thanks."
            }
        },
        {
            "name": "Program CustomField includes + Reseller",
            "enabled": true,
            "condition": {
                "field": "Program",
                "operator": "CONTAINS",
                "value": "+ Reseller"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, this is Reseller customer. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE"
            }
        },
        {
            "name": "Ticket Problem CustomField - Churn AI",
            "enabled": true,
            "condition": {
                "field": "TicketProblem",
                "operator": "EQUALS",
                "value": "Churn AI"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE",
                "comment": "Dear All, this is ChurnAI customer. We will check and transfer the ticket to the relevant queue. Thanks."
            }
        },
        {
            "name": "Ticket Problem CustomField - Customer Feedback",
            "enabled": true,
            "condition": {
                "field": "TicketProblem",
                "operator": "EQUALS",
                "value": "Customer Feedback"
            },
            "event": {
                "queue": "Level2-SbS-Commander",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE",
                "comment": "Dear Level2-SbS-Commander, this is a Customer Feedback ticket, and the fiber results are good. Please check the customer's CPE and ONU details. Thanks."
            }
        },
        {
            "name": "Tag CustomField - {Tag}",
            "enabled": true,
            "condition": {
                "field": "Tags",
                "operator": "IN",
                "value": [
                    "Night Check",
                    "Android Box"
                ]
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE",
                "comment": "Dear All, this is a {Tag} ticket. We will check and transfer the ticket to the relevant queue. Thanks."
            }
        },
        {
            "name": "Root Cause Custom Field - {RootCause}",
            "enabled": true,
            "condition": {
                "field": "RootCause",
                "operator": "IN",
                "value": [
                    "Termination Saved",
                    "Password & SSID Changed"
                ]
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, this is a {RootCause} ticket. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE"
            }
        },
        {
            "name": "Plan Start Date Within 30 Days",
            "enabled": true,
            "condition": {
                "field": "PlanStartDate",
                "operator": "WITHIN",
                "value": 30,
                "unit": "days"
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, this Local Service ID has a complaint within the first {PlanStartDateTimeWindow} days of the plan start date. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE"
            }
        },
        {
            "name": "Abnormal Usage (Under 1GB in last 24 hr)",
            "enabled": true,
            "condition": {
                "field": "IsUsageOverGB",
                "operator": "IS_FALSE",
                "value": 1
            },
            "event": {
                "queue": "Network Operation Center (NOC)",
                "comment": "Dear All, the ONU's usage was under {CPEAbnormalUsageInGB} GB in the last 24 hours. We will check and transfer the ticket to the relevant queue. Thanks.",
                "suspected_area_of_issue": "Customer Site",
                "root_cause_category": "Customer-CPE"
            }
        }
    ]
}
```
## Interfaces (API Contracts)

### Endpoints Summary

| Direction | Method | Endpoint | Auth |
|---|---|---|---|
| RT Web → RT-EXT-API | POST | `/api/v1/noc-automation/remote-resolve` | `Bearer <TOKEN>` |
| CPEMS → RT-EXT-API | POST | `/api/v1/bcs/callback` | `Bearer <BCS_WEBHOOK_TOKEN>` |
| RT Report Dashboard → RT-EXT-API | GET | `/api/v1/noc-automation/report/summary` | `Bearer <TOKEN>` |
| RT Report Dashboard  → RT-EXT-API | GET | `/api/v1/noc-automation/report/runs` | `Bearer <TOKEN>` |

### Remote Resolve Trigger Request Payload - /api/v1/noc-automation/remote-resolve

```json
{
  "id": "2851331",
  "status": "new",
  "queue": "Network Operation Center (NOC)",
  "queue_id": 12,
  "created": "2026-11-16 03:15:19",
  "custom_fields": {
    "local_service_id": "LS0012345",
    "cpe_id": "SCP000112",
    "service_type": "MNet",
    "opi_site_code": "",
    "program": "Home",
    "tags": [],
    "ticket_problem": "No Internet",
    "root_cause": "",
    "plan_start_date": "",
    "resolution_description": "",
    "ticket_no": "…", "service_area": "…", "township": "…"
  }
}
```

### Event Payload — rt-external-api → rtutil (Kafka)

```json
{
  "id": "2851331",
  "run_id": "6ad204d7-…",
  "is_remote_resolved": true,
  "queue": "Network Operation Center (NOC)",
  "target_queue": "Customer Support",
  "status": "Resolved",
  "comment": "Dear CS, Customer's ONU and CPE results are good. We will proceed with remote resolution. Thanks.",
  "custom_fields": {
    "cpe_id": "SCP000112",
    "suspected_area_of_issue": "Customer Site",
    "root_cause_category": "Customer-ONU",
    "service_root_cause": "Remote Resolve",
    "root_cause": "Remote Resolve",
    "resolution_description": "NOC Remote Resolve",
    "resolution_fiber_onu_signal_dbm": "-20.45"
  }
}
```

## 5. RT External API Configuration

```bash
# -----------------------------------------------------------------------------
# 1. RT External API Workflow engine and RT custom field IDs
# -----------------------------------------------------------------------------
WORKFLOW_ENGINE_CONFIG_DIR=workflow_engine_configs
WORKFLOW_ENGINE_INIT_FILE=main.json
CUSTOM_FIELD_IDS="91,124,115,89,92,292,295,298,304,208,106,231,88,305,313"
PROTECTED_TICKET_PROBLEM_VALUES=Churn AI,Customer Feedback,Installation Error

# -----------------------------------------------------------------------------
# 2. Node-RED (fetches the CPE status)
# -----------------------------------------------------------------------------
NODE_RED_BASE_URL=
NODE_RED_CPE_PATH=/api/v1/cpe/{cpe_id}/telemetry
NODE_RED_API_KEY=
NODE_RED_TIMEOUT=30
NODE_RED_MAX_RETRIES=3
NODE_RED_RETRY_DELAY_MS=1000
NODE_RED_MAX_CONCURRENCY=8

# -----------------------------------------------------------------------------
# 3. Kafka producer (sends the remote resolve job to rtutil)
# -----------------------------------------------------------------------------
KAFKA_BROKERS=
KAFKA_CLIENT_ID=
KAFKA_TOPIC_REMOTE_RESOLVE=
KAFKA_PROTOCOL=SASL_PLAINTEXT
KAFKA_MECHANISM=SCRAM-SHA-512
KAFKA_USER=
KAFKA_PASSWORD=

# -----------------------------------------------------------------------------
# 4. Retry worker (retries a failed CPE fetch / Kafka publish)
# -----------------------------------------------------------------------------
RETRY_WORKER_ENABLED=false
RETRY_WORKER_POLL_INTERVAL_MS=30000
RETRY_WORKER_BACKOFF_SCHEDULE=1m,3m,5m
RETRY_WORKER_BATCH_SIZE=20
RETRY_WORKER_LOCK_TTL_MS=300000

# -----------------------------------------------------------------------------
# 5. Publish timeout sweeper (closes runs stuck in a state)
# -----------------------------------------------------------------------------
SWEEPER_BATCH_SIZE=20
PUBLISHED_TIMEOUT_ENABLED=true
API_STUCK_TIMEOUT_MINUTES=5
CPE_FETCH_TIMEOUT_MINUTES=5

RTUTIL_STUCK_TIMEOUT_MINUTES=10
PUBLISHED_SWEEP_INTERVAL_MS=60000

BCS_SWEEP_INTERVAL_MS=60000
BCS_SWEEPER_ENABLED=true
BCS_RESULT_GIVE_UP_MINUTES=10

# -----------------------------------------------------------------------------
# 6. BCS (CPEMS router system) results: webhook and result sweeper
# -----------------------------------------------------------------------------
BCS_WEBHOOK_TOKEN=
BCS_CALLBACK_URL=http://${DOMAIN_HOST}/api/v1/bcs/callback
BCS_API_BASE_URL=
BCS_API_KEY=

# -----------------------------------------------------------------------------
# 7. NOC automation report (/api/v1/noc-automation/report)
# -----------------------------------------------------------------------------
NOC_AUTOMATION_REPORT_NOC_QUEUE=Network Operation Center (NOC)
NOC_AUTOMATION_REPORT_SYNC_ENABLED=true
NOC_AUTOMATION_REPORT_SYNC_KEY_PATTERN=quar:api_failed:*
NOC_AUTOMATION_REPORT_SYNC_RECENT_WINDOW_HOURS=24

# -----------------------------------------------------------------------------
# 8. Logging
# -----------------------------------------------------------------------------
LOG_LEVEL=info
GORM_LOG_LEVEL=warn
LOG_FILE_ENABLED=true
LOG_FILE=logs/app.log
```
## 6. RTUtil-ClI Configuration (.rtutil-noc-remote-resolve.json)

```bash
{
  "logging": {
    "file": {
      "enabled": true,
      "name": "{{.WorkingDir}}/.tmp/{{.Timestamp.Format \"2006-01-02\"}}/{{if .IncludeTimestamp}}{{.Timestamp.Format \"2006-01-02_1504\"}}{{else}}rtutil{{end}}.log",
      "timestamp_in_name": true
    },
    "level": "info"
  },
  "rt": {
    "api": {
      "base_url": "https://<rt-host>/REST/2.0",
      "token": "token <rt-api-token>"
    },
    "database": {
      "host": "<rt-db-host>",
      "name": "rt5",
      "password": "<rt-db-password>",
      "port": "3306",
      "username": "<rt-db-user>"
    },
    "ticket": {
      "rootcauses": [
        292,
        295,
        298,
        92,
        91
      ],
      "csv_columns_field_mapping": [
        {
          "json": "root_cause",
          "rest": "Root Cause"
        },
        {
          "json": "root_cause_category",
          "rest": "Root Cause Category"
        },
        {
          "json": "service_root_cause",
          "rest": "Service Root Cause"
        },
        {
          "json": "suspected_area_of_issue",
          "rest": "Suspected Area Of Issue"
        },
        {
          "json": "resolution_description",
          "rest": "Resolution Description"
        },
        {
          "json": "resolution_fiber_onu_signal_dbm",
          "rest": "Resolved Fiber ONU Signal dBm"
        },
        {
          "json": "ticket_problem",
          "rest": "Ticket Problem"
        },
        {
          "json": "on_site_resolution",
          "rest": "On-Site Resolution"
        },
        {
          "json": "cpe_id",
          "rest": "CPE ID"
        }
      ],
      "excluded_header_columns": [
        "ID",
        "id",
        "comment",
        "target_queue",
        "Target Team",
        "message",
        "Comment",
        "Action"
      ]
    }
  },
  "kafka": {
    "config": {
      "consumer": {
        "auto_commit": "true",
        "auto_offset": "latest",
        "brokers": "<broker1:port>,<broker2:port>",
        "client_id": "frnt-kafka-group",
        "group_id": "frnt-rt-ticket",
        "mechanism": "SCRAM-SHA-512",
        "password": "<kafka-password>",
        "protocol": "SASL_PLAINTEXT",
        "topic": "<remote-resolve-topic>",
        "username": "<kafka-user>"
      }
    }
  },
  "cpems_api": {
    "bcs_url": "https://<peppermint-host>/api/v2/cpes/{cid}/channel-selections",
    "api_key": "<cpems-api-key>",
    "callback_url": "",
    "retry": 3,
    "timeout": "10s"
  }
}

```

## 7. RTUtil-CLI Run Command 
```
./rtutil ticket kafka-remote-resolve --config ./.rtutil-noc-remote-resolve.json
```

## 8. Related Work

- Epic #22947 NOC Ticket Auto-Processing, Stories #22949 to #22959, Tasks #22948, #22960 to #22964
- #21503 Node-RED API for the Remote Resolve automation
- #22497 Peppermint asynchronous BCS API
- [R2026-08](/en/products/rt/releases/R2026-08): Resolved Count fix for tickets whose queue and status are changed together by this automation
- [Peppermint v1.2.0 release notes](/en/products/cpems/peppermint/releases/v1-2-0)
