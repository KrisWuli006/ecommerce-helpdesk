'use strict'
// This public tour is entirely client-side. Its cases, people and deadlines
// are fictional. No login, user information, real ticket IDs or remote I/O.
const el = id => document.getElementById(id)
const en = document.documentElement.lang==='en'
const t = (zh,english) => en ? english : zh
const cases=[
 ['UK',304,'Iris W.','shipping',-22,false,
  t('包裹显示已送达，但我还没收到。','The parcel shows delivered, but I cannot find it.'),
  [t('物流签收时间','Delivery scan'),t('跟进回访','Follow-up')]],
 ['US',215,'Casey M.','returns',38,true,
  t('外套只试穿了一次。我想换小一码，寄回运费谁付？','I only tried the jacket on once. Who pays return postage if I exchange it for a smaller size?'),
  [t('签收时间','Delivery date'),t('包装与吊牌','Packaging and tags'),t('寄回运费','Return postage'),t('换货库存','Replacement stock')]],
 ['UK',315,'Jamie S.','returns',116,false,
  t('台灯还没有拆封，第一次换货可以上门取件吗？','The lamp is still sealed. Can you arrange pickup for my first exchange?'),
  [t('首次换货','First exchange'),t('配件与包装','Parts and packaging'),t('预约取件','Pickup appointment')]],
 ['US',221,'River L.','product',376,false,
  t('M 码胸围和衣长分别是多少？','What are the chest and length measurements for size M?'),
  [t('商品规格','Product dimensions'),t('售后回访','Follow-up')]],
 ['UK',319,'Alex R.','product',620,true,
  t('灯罩和底座的包装都要保留吗？','Should I keep both the shade and base packaging?'),
  [t('产品型号','Product model'),t('包装说明','Packing guide')]],
 ['US',228,'Drew T.','invoice',720,true,
  t('订单完成后怎么申请电子发票？','How can I request an e-invoice after the order is complete?'),
  [t('开票条件','Invoice eligibility'),t('售后回访','Follow-up')]],
]
const shops={US:t('青岚户外','Trail'),UK:t('栖木家居','Lumin')}
const blank=()=>({market:'all',topic:'all',priority:'all'})
let filters=blank(),saved=null,selected=215
const makeState=()=>cases.map(([market,id,name,topic,minutes,mine,question,checks])=>({
  market,id,name,topic,minutes,mine,question,checks,recorded:id===215?2:0,done:id===215?1:0
}))
let rows=makeState()
const options=[
 ['all',t('全部待办','Open'),()=>true],
 ['urgent',t('需优先处理','Urgent'),r=>r.minutes<=240],
 ['unassigned',t('待接手','Unassigned'),r=>!r.mine],
 ['mine',t('我负责的','Mine'),r=>r.mine]
]
const node=(tag,text,cls='')=>{const item=document.createElement(tag);item.textContent=text;item.className=cls;return item}
const button=(title,fn)=>{const b=node('button',title);b.type='button';b.onclick=fn;return b}
const pressed=(b,v)=>b.setAttribute('aria-pressed',String(v))
function describe(f){
 return [shops[f.market],f.topic==='all'?'':Array.from(el('topic').options).find(o=>o.value===f.topic)?.text,
  f.priority==='all'?'':options.find(v=>v[0]===f.priority)[1]].filter(Boolean).join(' · ')
}
function report(text=''){el('outcome').textContent=text}
function render(){
 el('store').value=filters.market
 el('topic').value=filters.topic
 const inStore=rows.filter(r=>filters.market==='all'||r.market===filters.market)
 const urgent=options.find(v=>v[0]===filters.priority)
 const filtered=inStore.filter(r=>urgent[2](r)&&(filters.topic==='all'||filters.topic===r.topic))
 if(!filtered.find(r=>r.id===selected))selected=filtered[0]?.id
 el('counts').replaceChildren(...options.map(([key,title,fn])=>{
   const b=button('',()=>{filters.priority=key===filters.priority?'all':key;render()})
   b.append(node('span',title),node('b',String(inStore.filter(fn).length)))
   b.dataset.key=key
   pressed(b,key===filters.priority)
   return b
 }))
 el('total').textContent=t('待办队列','Queue')+' · '+filtered.length
 el('empty').hidden=!!filtered.length
 el('save').disabled=!describe(filters)
 el('saved').hidden=!saved
 if(saved)el('restore').textContent=describe(saved)
 el('records').replaceChildren(...filtered.map(r=>{
    const b=button('',()=>{selected=r.id;render()})
    const person=node('span','','ops-customer')
    person.append(node('strong',r.name+' · '+r.market),node('small',r.question))
    const tag=r.minutes<0?t('已超 ','Overdue '):t('剩余 ','Due in ')
    const mins=Math.abs(r.minutes)
    const amount=mins<60?mins+t(' 分钟','m'):Math.floor(mins/60)+t(' 小时 ','h ')+mins%60+t(' 分钟','m')
    const badge=node('span','','ops-time')
    badge.append(node('b',tag+amount,r.minutes<0?'late':r.minutes<=240?'urgent':''),node('small',r.mine?(r.recorded?t('待核对 ','Checks ')+(r.recorded-r.done):t('我负责','Mine')):t('待接手','Unassigned')))
    b.append(node('i',r.name[0]),person,badge)
    pressed(b,r.id===selected)
    return b
 }))
 const active=filtered.find(r=>r.id===selected)
 el('case').hidden=!active
 el('idle').hidden=!!active
 if(!active)return
 el('selected').textContent=active.name+' · #'+active.id
 el('local').textContent=shops[active.market]+' · '+active.market
 el('question').textContent=active.question
 el('plan').replaceChildren(...active.checks.map((name,index)=>{
   const item=node('div','')
   const marker=index<active.done?'done':index<active.recorded?'keep':'add'
   item.dataset.state=marker
   item.append(node('i',marker==='done'?'✓':marker==='keep'?'●':'+'),node('span',name),node('small',marker==='done'?t('已核对','Done'):marker==='keep'?t('保留待办','Keep'):t('新增待办','Add')))
   return item
 }))
 const full=active.recorded===active.checks.length
 el('apply').disabled=full
 el('apply').textContent=!active.mine?t('模拟接手这条会话','Claim demo case'):full?t('已补齐交接清单','All checks recorded'):t('确认补齐 ','Add ')+(active.checks.length-active.recorded)+t(' 项待办',' checks')
 report(full?t('已核对项保留，未发信，未修改订单。','Completed work preserved. No message or order changes.'):t('仅本页模拟，不发送消息。','Simulation only. Nothing sent.'))
}
el('apply').onclick=()=>{
 const row=rows.find(r=>r.id===selected)
 if(!row)return
 if(!row.mine){
   row.mine=true
   if(filters.priority==='unassigned')filters.priority='mine'
   render()
   report(t('模拟接手成功。确认预览后再补齐待办。','Case claimed in this demo. Review the proposed checks.'))
   return
 }
 row.recorded=row.checks.length
 render()
}
el('store').onchange=e=>{filters.market=e.target.value;render()}
el('topic').onchange=e=>{filters.topic=e.target.value;render()}
el('quick').onclick=()=>{filters={market:'all',topic:'returns',priority:'urgent'};selected=215;render()}
el('save').onclick=()=>{saved={...filters};render()}
el('restore').onclick=()=>{if(saved)filters={...saved};render()}
el('remove').onclick=()=>{saved=null;render()}
el('clear').onclick=()=>{filters=blank();render()}
el('reset').onclick=()=>{filters=blank();selected=215;rows=makeState();saved=null;render()}
render()
