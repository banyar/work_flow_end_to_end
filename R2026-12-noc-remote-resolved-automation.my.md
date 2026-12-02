# NOC Remote Resolved Automation 

## ၁. ခြုံငုံသုံးသပ်ချက်

**Feature အမည်:** NOC Ticket Auto-Processing နှင့် Remote Resolve
**Feature Code:** NOC-AUTO (acceptance criteria RT-NOC-AUTO-AC01 မှ AC50)
**Component များ:** [RT External API (noc_automation)](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tree/noc-remote-resolved-automation) [tag `1.2.6-rc.1`](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tags/1.2.6-rc.1)၊ RT Util (remote-resolved-queue-transfer)၊ RT Data Core၊ Pipeline Report
**Feature နယ်ပယ်:** NOC ticket ကိုင်တွယ်ခြင်း၊ Remote Resolve၊ 2.4 GHz channel optimization (BCS)၊ Transaction Log နှင့် daily report
**ပြောင်းလဲမှု အမျိုးအစား:** Feature အသစ်
**သက်ဆိုင်သော Queue များ:** Network Operation Center (NOC)၊ Customer Support၊ LANOps၊ Passive-Infra၊ Level2-SbS-Commander
**Epic:** Redmine #22947 (Story #22949 မှ #22959)
**PRD:** [NOC Ticket Auto-Processing PRD](/en/products/rt/requirements/noc-ticket-automation-prd)
**Detail Reference:** [Rule များ၊ contract များ၊ comment စာသားများ](/en/products/rt/requirements/noc-ticket-automation-detail-reference)

### ၁.၁ ရည်ရွယ်ချက်

Ticket တစ်ခု NOC queue ထဲ ရောက်လာတာနဲ့ automation က အဲ့ ticket ကို စစ်ဆေးပါတယ်။ ပြီးရင် CPE နဲ့ network data ကို စုဆောင်းပြီး သဘောတူထားတဲ့ troubleshooting rule တွေနဲ့ တိုက်စစ်ကာ ရလဒ်အတိုင်း လုပ်ဆောင်ပါတယ်။ Ticket ကို မှန်ကန်တဲ့ queue ဆီ field နဲ့ comment မှန်မှန်ကန်ကန် ထည့်ပြီး ရွှေ့ပေးတာ ဒါမှမဟုတ် Remote Resolve လုပ်ပြီး customer ရဲ့ CPE အတွက် 2.4 GHz channel optimization (BCS) ကို စတာ လုပ်ပါတယ်။

ဒီ release မတိုင်ခင်က NOC engineer တစ်ယောက်က CPE data ကို system အများကြီးကနေ လက်နဲ့ စုရပါတယ်။ ပြီးရင် rule တွေနဲ့ ကိုယ်တိုင် စစ်၊ CSV ကို Cloud Share ကနေ upload လုပ်ပြီးမှ RT မှာ resolve ဒါမှမဟုတ် transfer လုပ်ရပါတယ်။ Scheduled job ကလည်း ၂ နာရီ တစ်ကြိမ်ပဲ run ပါတယ်။ ဒီ release က အဲ့ လက်လုပ်အဆင့်တွေကို ဖယ်ရှားပြီး ticket တစ်ခုချင်းစီကို NOC ရောက်တာနဲ့ ချက်ချင်း process လုပ်ပါတယ်။

ရည်မှန်းချက်က Remote Resolve MTTR ကို **၅ မိနစ်အောက်** ရောက်အောင်ပါ။ Ticket တစ်ခုမှ တိတ်တိတ်ဆိတ်ဆိတ် ပျောက်မသွားရပါ။ Ticket တိုင်းမှာ မှတ်တမ်း ရှိရမယ်၊ automation က မပြီးအောင် လုပ်နိုင်တဲ့ ticket တွေကို လူကိုယ်တိုင် follow-up လုပ်နိုင်အောင် စာရင်းပြရမယ်။

## ၂. Business Context

### ၂.၁ ဘယ်သူတွေ သုံးလဲ

| အသုံးပြုသူ | သူတို့အတွက် ဘာပြောင်းလဲ |
|---|---|
| NOC engineer | ပုံမှန် ticket တွေကို automation က အလိုအလျောက် ကိုင်တွယ်ပေးတယ်။ လွှဲလိုက်တဲ့ ticket တွေမှာ စစ်တွေ့ချက်ကို comment ထဲ ထည့်ပေးထားတယ်။ |
| NOC Manager | ဆုံးဖြတ်ချက်တိုင်းကို မှတ်တမ်းတင်ထားတယ်။ လူကိုယ်တိုင် ကြည့်ရမယ့် ticket (Manual Check) တွေကို daily report မှာ ပြတယ်။ |
| Customer Support၊ LANOps၊ Passive-Infra၊ Level2-SbS-Commander | Ticket ကို အကြောင်းရင်းနဲ့တကွ မှန်ကန်တဲ့ queue ထဲ ရောက်ပြီးသား ရတယ်။ |
| Customer | Remote Resolve ပြီးရင် ပြဿနာ မြန်မြန် ပြေလည်ပြီး Wi-Fi channel လည်း ကောင်းလာတယ်။ |

### ၂.၂ Non-Functional စည်းကမ်း

RT က load များနေပြီးသားမို့ automation ကို **RT framework အပြင်ဘက်မှာ** (RT application နဲ့ သူ့ database အပြင်မှာ) run ပါတယ်။ RT data ကို ဖတ်ပြီး ticket update တွေကို RT REST2 ကနေ ရေးပါတယ်။ Flow က asynchronous ပါ: ဆုံးဖြတ်ချက်ကို Kafka ကနေ ပို့ပြီး RT update ကို သီးခြား worker (RT Util) က လုပ်ပါတယ်။

## ၃. Scope

### ၃.၁ ပါဝင်သည်

- Ticket ကို NOC queue ထဲ assign လုပ်တာနဲ့ အလိုအလျောက် စတင်ခြင်း
- Eligibility စစ်ဆေးခြင်းနှင့် ၂၄ နာရီ duplicate စစ်ဆေးခြင်း
- Node-RED ကနေ CPE နှင့် network data ရယူခြင်း
- Workflow Engine ထဲက decision rule များ: Network Good အရင်၊ ပြီးမှ Category Type
- RT ticket update: queue၊ status၊ custom field နှင့် comment
- CPEMS / Peppermint ကနေ Remote Resolve နှင့် 2.4 GHz channel optimization (BCS)
- Kafka ကနေ RT Util ဆီ event ပို့ခြင်း
- Automation က မပြီးအောင် လုပ်နိုင်တဲ့ ticket တွေအတွက် Manual Check
- Transaction Log နှင့် daily report

### ၃.၂ မပါဝင်ပါ

- Fail ဖြစ်တဲ့ call နဲ့ publish တွေကို အချိန်ဇယားနဲ့ ပြန်ကြိုးစားတဲ့ retry worker (code ရှိပြီးသားဖြစ်ပေမဲ့ `RETRY_WORKER_ENABLED=false` နဲ့ ပိတ်ထားပါတယ်။ နောက် release မှာ ထည့်ပါမယ်)
- Manual Check ticket တွေကို RT မှာ အမှတ်အသားလုပ်ခြင်း၊ ဥပမာ Pending ပြောင်းခြင်း (ticket life-cycle ကို ပြန်သုံးသပ်ဖို့ လိုပါတယ်)
- 5 GHz channel optimization
- ဆုံးဖြတ်ချက်ရပြီးသား ဖြစ်ပေမဲ့ NOC queue ထဲမှာ ကျန်နေတဲ့ ticket တွေအတွက် scheduled job

## ၄. Solution Design

### ၄.၁ Component များ

| Component | Repository | တာဝန် |
|---|---|---|
| RT Web UI | rt_web_ui | Ticket NOC ဆီ assign ဖြစ်ရင် automation ကို ခေါ်တယ်။ |
| RT External API | [noc_automation](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tree/noc-remote-resolved-automation) · [tag `1.2.6-rc.1`](https://git.frontiir.net/sa-dev/rt-external-api-v1/-/tags/1.2.6-rc.1) | Request ကို လက်ခံ၊ eligibility စစ်၊ Node-RED ခေါ်၊ Workflow Engine run ပြီး ဆုံးဖြတ်ချက်ကို Kafka ဆီ ပို့တယ်။ BCS webhook၊ sweeper များနှင့် report API လည်း ဒီမှာ ရှိတယ်။ |
| RT Util | remote-resolved-queue-transfer | Kafka ကနေ ဆုံးဖြတ်ချက်ကို ယူ၊ ticket status ကို ဆုံးဖြတ်၊ BCS ကို စပြီး RT ticket ကို update လုပ်တယ်။ |
| RT Data Core | rtdatacore | `pipeline_runs` နှင့် `pipeline_run_events` table (Transaction Log) အတွက် shared library။ |
| Pipeline Report | pipeline_report | Transaction Log ပေါ်မှာ အခြေခံတဲ့ daily report နှင့် in-progress view။ |
| Node-RED / SbS Metrics | (အပြင်ဘက်၊ #21503) | Rule တွေ လိုအပ်တဲ့ CPE၊ ONU၊ OLT နှင့် usage data ကို ပြန်ပေးတယ်။ |
| Peppermint (CPEMS) | (အပြင်ဘက်၊ #22497) | BCS job ကို run ပြီး ရလဒ်ကို webhook နဲ့ ပြန်ပို့တယ်။ |

### ၄.၂ Pipeline State များ

Request တစ်ခုတိုင်းက `pipeline_runs` ထဲမှာ run တစ်ခု ဆောက်ပါတယ်။ အဆင့်တိုင်းကို `pipeline_run_events` ထဲ ထပ်ထည့်ပါတယ်။ ဒီ table ၂ ခုကို ပေါင်းပြီး Transaction Log လို့ ခေါ်ပါတယ်။

| အဆင့် | State များ |
|---|---|
| လက်ခံခြင်း | `RECEIVED`၊ `NOT_ELIGIBLE`၊ `ALREADY_PROCESSED`၊ `API_UNREACHABLE` (RT Web UI က RT External API ကို ဆက်သွယ်မရခဲ့လို့ request ကို သိမ်းထားပြီး နောက်မှ မှတ်တမ်းတင်တာ) |
| Data နှင့် ဆုံးဖြတ်ချက် | `FETCHING_CPE_STATUS`၊ `CPE_NOT_FOUND`၊ `WORKFLOW_EVALUATED` |
| ပို့ဆောင်ခြင်း | `PUBLISHED` |
| RT Util | `CONSUMED`၊ `CONSUME_VALIDATION_FAILED`၊ `BCS_UPDATING`၊ `RT_UPDATING`၊ `SKIPPED`၊ `RT_UPDATE_FAILED` |
| ပြီးဆုံး | `TICKET_COMPLETED`၊ `FULLY_COMPLETED` |
| မအောင်မြင် | `FAILED_PERMANENT` |

### ၄.၃ ကိုးကား Page များ

ဒီ section မှာ HTML page ၄ ခုကို မိတ်ဆက်ထားပါတယ်:

- System Design က system တစ်ခုချင်း ဘာလုပ်လဲ၊ ဘယ်သူ့ကို ခေါ်လဲ ပြပါတယ်။
- State Flow က ticket တစ်စောင် state တွေကို ဘယ်လို ဖြတ်သွားလဲ အသေးစိတ် ရှင်းပြပါတယ်။
- Workflow Engine က ticket ကို ဘယ် queue ပို့မလဲ ဆုံးဖြတ်ပုံကို ရှင်းပြပါတယ်။
- Database Schema က Transaction Log table တွေကို အသေးစိတ် ရှင်းပြပါတယ်။

Page အားလုံးမှာ မြန်မာ / English ပြောင်းတဲ့ ခလုတ် ပါပါတယ်။ Release လုပ်ထားတဲ့ code နဲ့လည်း တိုက်စစ်ပြီးသားပါ။

**ဖွင့်နည်း:** Link ကို click နှိပ်ပြီး download လုပ်ပါ။ ပြီးရင် download ဖြစ်လာတဲ့ file ကို browser (Chrome / Firefox) နဲ့ ဖွင့်ကြည့်ပါ။

**သတိပြုရန်:** Link က Developers group ထဲ ပါတဲ့သူ (login ဝင်ထားသူ) ပဲ download လုပ်လို့ ရပါတယ်။

| Page | ဘာပြလဲ | ဘယ်အချိန် ဖတ်ရမလဲ |
|---|---|---|
| [System Design](/oapp/noc_remote_resolve_system_design.htm) | RT ticket NOC queue ရောက်တာကနေ update ပြီးတဲ့အထိ system တစ်ခုချင်း ဘာလုပ်လဲ၊ ဘယ်သူ့ကို ခေါ်လဲ | System တစ်ခုလုံး ဘယ်လို ချိတ်ဆက်ထားလဲ အရင် နားလည်ချင်တဲ့အခါ |
| [State Flow](/oapp/noc_remote_resolve_state_flow.htm) | Ticket တစ်စောင် component တွေနဲ့ state တွေကို ဘယ်လို ဖြတ်သွားလဲ | Ticket တစ်စောင်ကို RT ကနေ နောက်ဆုံး state အထိ လိုက်ကြည့်ချင်တဲ့အခါ |
| [Workflow Engine](/oapp/noc_workflow_engine.htm) | CPE data ရပြီးနောက် ticket ကို ဘယ် queue ပို့မလဲ၊ ဘယ် field ပြင်မလဲ ဆုံးဖြတ်ပုံ (workflow_engine_configs/ JSON ကနေ ထုတ်ထား) | Ticket တစ်စောင် ဘာကြောင့် ဒီ queue ကို ရောက်သွားလဲ သိချင်တဲ့အခါ |
| [Database Schema](/oapp/pipeline_db_schema.htm) | Transaction Log table တွေနဲ့ အဆင့်တစ်ခုချင်းစီက ဘာရေးလဲ | DB ထဲမှာ run တစ်ခုကို ဖတ်ချင် (သို့) query လုပ်ချင်တဲ့အခါ |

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

## ၅. RT External API Configuration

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
## 8. ဆက်စပ် အလုပ်များ

- Epic #22947 NOC Ticket Auto-Processing၊ Story #22949 မှ #22959၊ Task #22948၊ #22960 မှ #22964
- #21503 Remote Resolve automation အတွက် Node-RED API
- #22497 Peppermint asynchronous BCS API
- [R2026-08](/en/products/rt/releases/R2026-08): ဒီ automation က queue နဲ့ status ကို တစ်ပြိုင်နက် ပြောင်းတဲ့ ticket တွေအတွက် Resolved Count bug fix
- [Peppermint v1.2.0 release notes](/en/products/cpems/peppermint/releases/v1-2-0)
