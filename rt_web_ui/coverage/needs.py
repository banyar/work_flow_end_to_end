# What each 🟡/❌ AC still needs before it can be ✅ (shown in coverage_ui.html).
# kind: test = a unit test to write, code = a code change (then a test),
#       decide = a PO/team decision (the code differs from the AC text).
# where: the file the test or change goes in (relative to the RT folder).
NA = 'NocAutomationCodeMerge/noc_automation/frontiir/'
RU = 'NocAutomationCodeMerge/remote-resolved-queue-transfer/internal/'


def n(kind, mm, en, where=''):
    return dict(kind=kind, mm=mm, en=en, where=where)


NEEDS = {
 'AC11': [
  n('decide', 'Node-RED error ဖြစ်ရင် ReOpen ticket ကို In Progress ပြောင်းမလား (code ပြင်)၊ ReOpen အတိုင်း ထားမလား (AC စာသား ပြင်) ဆုံးဖြတ်ပါ။',
    'On a Node-RED error, should a ReOpen ticket become In Progress (change the code) or stay ReOpen (change the AC text)?'),
 ],
 'AC15': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC16': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC17': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC18': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC19': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC20': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC21': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC22': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC31': [
  n('decide', 'Threshold ကို Node-RED က တွက်တယ်။ Node-RED ဘက်မှာ test ထည့်မလား၊ "Node-RED က တာဝန်ယူ" ဆိုပြီး PO note ထားမလား ဆုံးဖြတ်ပါ။',
    'The threshold is computed in Node-RED: add a Node-RED-side test, or a PO note that Node-RED owns it.'),
 ],
 'AC43': [
  n('test', 'RecordBCSResult ကို Skipped ရလဒ်နဲ့ ခေါ်ရင် run က TICKET_COMPLETED မှာ ကျန်ကြောင်း (FULLY_COMPLETED မဖြစ်) နဲ့ BCS ရလဒ် ရောက်ပြီးနောက် RT ကို ထပ် update မလုပ်ကြောင်း test ထည့်ပါ။',
    'Test that a Skipped BCS result leaves the run at TICKET_COMPLETED and that no RT update follows a BCS result.', 'rtdatacore/pkg/driven/rtdb/pipeline_run_repository_test.go'),
 ],
 'AC45': [
  n('test', 'Fail ဖြစ်တဲ့ run ရဲ့ created_at / updated_at / completed_at ကို တကယ် တန်ဖိုး စစ်ပါ (sqlmock args ဒါမှမဟုတ် live DB integration test)။',
    'Assert the failed run\'s created_at / updated_at / completed_at values (sqlmock args or a live-DB integration test).', 'rtdatacore/pkg/driven/rtdb/pipeline_run_repository_test.go'),
 ],
 'AC46': [
  n('code', 'rtutil ရဲ့ BCS start fail record မှာ API name (cpems)၊ attempts၊ kind (rejected / unavailable / timeout) ထည့်ပြီး test ထည့်ပါ။',
    'Record the API name (cpems), attempts and kind (rejected / unavailable / timeout) on rtutil\'s BCS start failure, with a test.', 'NocAutomationCodeMerge/remote-resolved-queue-transfer/internal/services/rtdb/pipeline_run_service.go'),
 ],
}
