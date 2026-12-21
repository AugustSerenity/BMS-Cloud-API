'use strict';
const $ = id => document.getElementById(id);
function el(tag, text, cls) {
  const n = document.createElement(tag);
  if (text != null) n.textContent = text;
  if (cls) n.className = cls;
  return n;
}
function button(text, fn) {
  const b = el('button', text);
  b.onclick = fn;
  return b;
}
const pretty = x => JSON.stringify(x, null, 2);
const list = x => Array.isArray(x) ? x : [];
const stamp = t => new Date(t).toLocaleString('ru-RU');
const tabs = {
  requests: ['Журнал HTTP', 'Приём|Метод|Путь|HTTP|мс|Источник|Ошибка|Время BMS|Запрос, Б|Ответ, Б|JSON запроса, Б|Сжатие'],
  gateways: ['Шлюзы', 'Серийный номер|Название|Версия ПО|Объект|Владелец|Помещение'],
  devices: ['Устройства', 'Шлюз|Канал|ID|Название|Описание'],
  realdata: ['Показания', 'Время BMS|Шлюз|Канал|ID|Точка|Параметр|Значение|Ед.'],
  alarms: ['Аварии', 'Время BMS|Шлюз|Канал|ID|Точка|Значение|Порог|Тип|Событие'],
  health: ['Состояние', 'Проверка|Результат'],
  jobs: ['Задания'],
  api: ['Тест API']
};
let tab = 'requests', page = 0, data = {}, rows = [], pending = false;
const limit = 50;
function select(key) {
  tab = key;
  page = 0;
  $('search').value = '';
  $('viewer').hidden = key === 'api' || key === 'jobs';
  $('tasks').hidden = key !== 'jobs';
  $('console').hidden = key !== 'api';
  $('errors').hidden = key !== 'requests';
  for (const b of $('tabs').children) b.classList.toggle('on', b.dataset.key === key);
  render();
  refresh();
}
for (const [k,[label]] of Object.entries(tabs)) {
  const b = button(label, () => select(k));
  b.dataset.key = k;
  $('tabs').append(b);
}
function endpoint(k) {return $('mode').value + (k === 'health' ? '/health' : '/debug/' + k)}
function metrics() {
  const logs = list(data.requests);
  const items = [
    ['Шлюзы', Object.keys(data.gateways || {}).length, 'gateways'],
    ['Устройства', Object.values(data.devices || {}).reduce((n, v) => n + list(v[0]?.device).length,0), 'devices'],
    ['Запросы в журнале', logs.length, 'requests'],
    ['Ошибки HTTP', logs.filter(x => x.status >= 400 && x.status!==426).length, 'requests']
  ];
  $('metrics').replaceChildren(...items.map(([title,n,key],i) => {
    const b = button(title, () => { $('onlyErrors').checked = i===3; select(key) });
    b.append(el('b', n, i===3 && n ? 'red' : ''));
    return b;
  }));
  const known = Object.keys(data.gateways || {});
  $('known').replaceChildren(...known.map(sn => new Option(sn,sn)));
}
async function refresh() {
  if (pending) return;
  pending = true;
  const rev=revision, current = tab, mode = $('mode').value;
  try {
    const keys = new Set(['requests','devices','gateways','health']);
    if(current==='jobs') keys.add('recall');
    if (current !== 'api') keys.add(current);
    const pairs = await Promise.all([...keys].map(async k => {
      const r = await fetch(endpoint(k), {cache:'no-store'});
      if (!r.ok) throw Error(r.status);
      return [k,await r.json()];
    }));
    if (mode !== $('mode').value) return;
    Object.assign(data,Object.fromEntries(pairs.filter(([k])=>k!=='recall'||rev===revision)));
    $('state').textContent = '●  Обновлено ' + new Date().toLocaleTimeString('ru-RU');
    $('state').className = '';
    $('warning').hidden = true;
    metrics();
    render();
  } catch (e) {
    $('state').textContent = '●  Нет обновлений';
    $('state').className = 'off';
    $('warning').textContent = 'Не удалось обновить данные. Проверьте запуск сервера. ' + e.message;
    $('warning').hidden = false;
  } finally {
    pending = false;
    if (current !== tab || mode !== $('mode').value) refresh();
  }
}
// Карта ячеек по разделу 4.12.1. Идентификатор оставляем видимым.
function point(key) {
  if (key === 'Comm_Status') return 'Состояние связи';
  const n = Number(key) - 8;
  if (!Number.isInteger(n) || n<0 || n>=4800 || n%2) return '—';
  const kind = ['Напряжение','Температура','Сопротивление','SOC','SOH'][Math.floor(n%1200/240)];
  return kind + ' · гр. ' + (1+Math.floor(n/1200)) + ' · АКБ ' + (1+n%240/2);
}
function collect() {
  const result = [];
  const add = (values,obj) => result.push({values,obj});
  const content = data[tab];
  if (!content) return result;
  if (tab==='health') add(['Сервер диагностики',content.status],content);
  else if (tab==='requests') {
    for (const r of [...content].reverse()) {
      if ($('onlyErrors').checked && (r.status<400 || r.status===426)) continue;
      add([stamp(r.at),r.method,r.path,r.status,r.duration_ms,r.remote,r.error,r.logdt,r.wire_bytes,r.response_bytes,r.json_bytes,
        r.content_encoding && r.wire_bytes && r.json_bytes ? (r.json_bytes/r.wire_bytes).toFixed(2)+'×' : '—'],r);
    }
  } else for (const [sn, packets] of Object.entries(content)) {
    for (const p of [...packets].reverse()) {
      if (tab==='gateways') add([sn,p.name,p.ver,p.site?.name,p.owner?.name,p.room?.name],p);
      if (tab==='devices') for (const d of list(p.device)) add([sn,d.channel,d.id,d.name,d.desc],d);
      if (tab==='realdata') for (const d of list(p.device)) for (const n of list(d.node))
        add([p.logdt,sn,d.channel,d.id,n.name,point(n.name),n.value,n.unit],p);
      if (tab==='alarms') add([p.logdt,sn,p.channel,p.device,p.name,p.value,p.threshold_value ?? p.threadhold_value,
        ['Выше порога','Ниже порога','Аномалия'][Number(p.type)] ?? p.type,
        ['Восстановление','Авария'][Number(p.flag)] ?? p.flag],p);
    }
  }
  return result;
}
function render() {
  if (tab==='api') return;
  if (tab==='jobs') return renderJobs();
  $('raw').href = endpoint(tab);
  $('raw').textContent = 'GET ' + endpoint(tab) + ' ↗';
  const head = el('tr');
  for (const col of tabs[tab][1].split('|')) head.append(el('th',col));
  head.append(el('th','Данные'));
  $('head').replaceChildren(head);
  rows = collect();
  draw();
}
function draw() {
  const query = $('search').value.trim().toLowerCase();
  const filtered = query ? rows.filter(r=>r.values.join(' ').toLowerCase().includes(query)) : rows;
  page = Math.min(page, Math.max(0, Math.ceil(filtered.length/limit)-1));
  const start = page * limit;
  const part = filtered.slice(start,start+limit);
  $('rows').replaceChildren(...part.map(({values,obj}) => {
    const tr = el('tr');
    values.forEach((v,i) => {
      const td = el('td');
      const text = v==null || v==='' ? '—' : String(v);
      td.title = text;
      if (tab==='requests' && i===3) td.append(el('span',text,v===426?'badge blue':v>=400?'badge bad':'badge'));
      else if (tab==='requests' && i===1) td.append(el('span',text,v==='GET'?'badge blue':'badge'));
      else td.textContent = text;
      if (tab==='requests' && i===2) td.className = 'mono';
      if (tab==='alarms' && i===8 && text==='Авария') td.className='red';
      tr.append(td);
    });
    const td = el('td');
    td.append(button(tab==='requests'?'Открыть':'JSON',()=>inspect(obj)));
    tr.append(td);
    return tr;
  }));
  $('empty').hidden = !!part.length;
  $('empty').textContent = query || (tab==='requests' && $('onlyErrors').checked) ?
    'Совпадений нет. Измените фильтр.' : 'Записей пока нет. Ожидаем данные от шлюза.';
  $('count').textContent = part.length ? (start+1)+'–'+(start+part.length)+' из '+filtered.length : '0 записей';
  $('prev').disabled = page===0;
  $('next').disabled = start+limit>=filtered.length;
}
function show(title,meta,text,raw) {
  $('parts').hidden=$('partInfo').hidden=true;
  $('parts').replaceChildren();
  $('detailTitle').textContent=title;
  $('meta').textContent=meta;
  $('payload').textContent=text;
  $('original').hidden=!raw;
  $('original').open=false;
  $('source').textContent=raw || '';
  $('copy').textContent='Копировать';
  $('detail').showModal();
}
function inspect(obj) {
  if (tab!=='requests') return show(tabs[tab][0],endpoint(tab),pretty(obj));
  let text=obj.body || 'Тело запроса отсутствует';
  const meta=[stamp(obj.at),obj.remote,obj.content_type,obj.content_encoding,obj.error];
  if (obj.truncated) meta.push('Исходные байты ограничены 64 КиБ');
  if (obj.base64 && !obj.content_encoding) {
    text=new TextDecoder().decode(Uint8Array.from(atob(text),ch=>ch.charCodeAt(0)));
    meta.push('Декодировано из Base64. Символ � обозначает повреждённые данные.');
  }
  if (obj.decoded_body !== undefined) {
    text=obj.decoded_body;
    meta.push('Распаковано · исходные байты в Base64');
    if (obj.trailing_nul) meta.push('Удалён завершающий байт 0x00');
    if (obj.decoded_truncated) meta.push('Показаны первые 64 КиБ после распаковки');
  } else if (obj.base64 && obj.content_encoding) meta.push('Исходные байты в Base64');
  try {text=pretty(JSON.parse(text))} catch {}
  show(obj.method+' '+obj.path+' · HTTP '+obj.status,meta.filter(Boolean).join(' · '),text,pretty(obj));
  const headers=h=>Object.entries(h||{}).flatMap(([k,vs])=>vs.map(v=>k+': '+v)).join('\n')||'Нет явных заголовков';
  const options=obj.recall ? ' · '+describe(obj.recall) : '';
  const parts=[
    ['Запрос', text, obj.wire_bytes+' Б до распаковки · JSON показан с отступами'],
    ['Заголовки запроса',headers(obj.request_headers),'Заголовки приложения · служебные значения могут быть скрыты'],
    ['Ответ',obj.response_body||'Ответ без тела',obj.response_bytes+' Б'+(obj.response_truncated?' · первые 64 КиБ':obj.response_body?' · '+(obj.response_body.endsWith('\n')?'LF в конце':'без LF'):'')+options],
    ['Заголовки ответа',headers(obj.response_headers),'Явные заголовки приложения. HTTP-сервер может дополнить их при отправке.']
  ];
  $('parts').hidden=$('partInfo').hidden=false;
  for (const [label,body,info] of parts){
    const b=button(label,()=>{
      for(const other of $('parts').children)other.classList.toggle('on',b===other);
      $('payload').textContent=body;
      $('payload').scrollTop=0;
      $('partInfo').textContent=info;
      $('copy').textContent='Копировать';
    });
    $('parts').append(b);
  }
  $('parts').children[obj.method==='GET'?2:0].click();
}
$('close').onclick=()=>$('detail').close();
$('copy').onclick=async()=>{
  try {await navigator.clipboard.writeText($('payload').textContent);$('copy').textContent='Скопировано'}
  catch {$('copy').textContent='Выделите текст вручную'}
};
$('json').onclick=()=>show('Ответ сервера',endpoint(tab),pretty(data[tab] ?? null));
$('onlyErrors').onchange=()=>{page=0;render()};
$('search').oninput=()=>{page=0;draw()};
$('prev').onclick=()=>{page--;draw()};
$('next').onclick=()=>{page++;draw()};
$('mode').onchange=()=>{
  data={}; page=0; dirty=false; $('formatMsg').textContent=''; jobNotice('');
  $('mode').className=$('mode').value?'testMode':'';
  metrics();
  select(tab==='api'?'requests':tab);
};
$('refresh').onclick=refresh;
setInterval(()=>{if($('auto').checked && !document.hidden && !$('detail').open) refresh()},5000);

const methods = [
  ['POST','gateway','Регистрация шлюза',sn=>({sn,name:'TestGate',ver:'1.0'})],
  ['GET','gateway','Получить шлюз'],
  ['POST','device','Регистрация устройств',()=>({device:[{channel:1,id:1,name:'PBAT600',desc:'Test'}]})],
  ['GET','device','Список устройств'],
  ['POST','realdata','Передать показания',()=>({logdt:now(),device:[{channel:1,id:1,node:[{name:8,value:13.65,unit:'V'}]}]})],
  ['POST','alarmdata','Передать событие',()=>({node:[{logdt:now(),channel:1,device:1,name:8,value:14.1,threshold_value:14,type:0,flag:1}]})],
  ['GET','calldata','Запрос интервалов'],
  ['DELETE','calldata','Удаление интервалов',()=>({node:[]})],
  ['GET','downfile','Список файлов'],
  ['PUT','downfile','Статус файла',()=>({node:[{md5:'9798a99f0add45a8f6c4d31e5e88281d',status:1}]})]
];
function now() {
  const d=new Date();
  return new Date(d.getTime()-d.getTimezoneOffset()*60000).toISOString().slice(0,19).replace('T',' ');
}
let index=0, ticket=0;
function serial(){return $('sn').value.trim()}
function path(){return '/'+methods[index][1]+(index?'/'+encodeURIComponent(serial()):'')}
function choose(i) {
  index=i;
  ticket++;
  const [verb,,title,example]=methods[i];
  [...$('methods').children].forEach((b,j)=>b.classList.toggle('on',i===j));
  $('operation').textContent=title;
  $('path').textContent=verb+' '+path();
  $('body').hidden=$('sample').hidden=!example;
  $('body').value=example ? pretty(example(serial())) : '';
  $('send').textContent='Отправить в тестовый кеш';
  $('live').hidden=verb!=='GET';
  $('hint').textContent='Для просмотра тестовых записей выберите «Тестовый кеш» вверху страницы. '+
    (i>=6?'Очередь доступна в разделе «Задания». Для DELETE укажите интервалы из GET. Файлы не передаются.':verb==='GET'?'Для тестового чтения сначала выполните POST с тем же номером. Для реальных данных выберите номер своего шлюза.':'Запрос не отправляется на оборудование.');
  $('resultTitle').textContent='Ответ';
  $('result').textContent='Запрос ещё не отправлен.';
}
async function send(live) {
  const [method]=methods[index];
  if (!serial() || /[/\\]/.test(serial()) || ['.','..'].includes(serial())) {
    $('result').textContent='Проверьте серийный номер.';return;
  }
  const route=path(),id=++ticket;
  const options={method,cache:'no-store'};
  if (method!=='GET') {
    options.headers={'Content-Type':'application/json'};
    options.body=$('body').value;
  }
  $('resultTitle').textContent='Запрос…';
  $('result').textContent='';
  try {
    const res=await fetch((live?'/live':'/test')+route,options);
    let text=await res.text();
    if (index===6 && !live && res.ok && id===ticket) methods[7][3]=()=>JSON.parse(text);
    if (id!==ticket) return;
    try{text=pretty(JSON.parse(text))}catch{}
    $('resultTitle').textContent=(live?'Данные BMS':'Тест')+' · HTTP '+res.status+' '+res.statusText;
    $('result').textContent=text || 'Ответ без тела.';
  } catch(e) {
    if (id===ticket) {$('resultTitle').textContent='Ошибка';$('result').textContent=e.message}
  }
}
methods.forEach(([verb,route],i)=>$('methods').append(button(verb+' /'+route,()=>choose(i))));
$('sn').oninput=()=>{
  $('path').textContent=methods[index][0]+' '+path();
  if (!index) {
    try {const v=JSON.parse($('body').value);v.sn=serial();$('body').value=pretty(v)}catch{}
  }
};
$('sample').onclick=()=>choose(index);
$('send').onclick=()=>send(false);
$('live').onclick=()=>send(true);
const labels={
  queued:'В очереди',offered:'Интервал выдан',done:'Получен DELETE',
  sent426:'426 отправлен',polled:'Получен GET /downfile',cancelled:'Отменено'
};
function asBMS(v){return v.replace('T',' ')+(v.length===16?':00':'')}
function localInput(t){
  const d=new Date(t);
  return new Date(t-d.getTimezoneOffset()*60000).toISOString().slice(0,16);
}
$('start').value=localInput(Date.now()-30*60000);
$('end').value=localInput(Date.now()-15*60000);
let submitting=false;
const optNames=['no_charset','no_lf','pretty','first_only'];
let dirty=false, saving=false, revision=0;
function describe(v){
  return [v.no_charset?'без charset':'с charset',v.no_lf?'без LF':'с LF',v.pretty?'с отступами':'компактный',v.first_only?'один интервал':'все интервалы'].join(' · ');
}
function formatPanel(){
  const v=data.recall;
  $('activeFormat').textContent=v?'Действует · '+describe(v):'Загрузка…';
  for(const k of optNames){
    $(k).disabled=!v||saving;
    if(v&&!dirty)$(k).value=v[k]?'1':'0';
  }
  $('defaults').disabled=$('applyFormat').disabled=!v||saving;
}
for(const k of optNames)$(k).onchange=()=>{
  dirty=true;
  $('formatMsg').textContent='Изменения не применены';
};
async function saveFormat(reset){
  if(!data.recall||saving)return;
  const mode=$('mode').value;
  const settings=Object.fromEntries(optNames.map(k=>[k,!reset&&$(k).value==='1']));
  if(!mode&&!confirm('Изменить ответ GET /calldata для всех шлюзов BMS? '+describe(settings)))return;
  saving=true;formatPanel();
  try{
    const r=await fetch(endpoint('recall'),{method:'POST',headers:{'X-BMS-Panel':'1','Content-Type':'application/json'},body:JSON.stringify(settings)});
    const result=await r.json();
    if(!r.ok)throw Error(result.error||r.status);
    revision++;
    if(mode===$('mode').value){
      dirty=false;data.recall=result;
      $('formatMsg').textContent='Применено к следующему запросу';
    }
  }catch(e){if(mode===$('mode').value)$('formatMsg').textContent='Не удалось применить. '+e.message}
  finally{saving=false;formatPanel()}
}
$('applyFormat').onclick=()=>saveFormat(false);
$('defaults').onclick=()=>saveFormat(true);
function renderJobs(){
  formatPanel();
  const q=data.jobs || {known:[],jobs:[],reports:[]};
  const target=$('target');
  const previous=target.value;
  if (target.dataset.known!==JSON.stringify(q.known)) {
    target.dataset.known=JSON.stringify(q.known);
    target.replaceChildren(...q.known.map(s=>new Option(s,s)));
    if (q.known.includes(previous)) target.value=previous;
  }
  const sn=target.value;
  $('sourceNote').textContent= !sn ? 'Ожидаем регистрацию или измерения. В тестовом кеше сначала отправьте POST /gateway через «Тест API».' :
    $('mode').value ? 'Тестовый кеш. Имитируйте опрос и подтверждения через «Тест API» с тем же номером.' :
    'Данные BMS. Шлюз сам опрашивает сервер. Источник запроса проверяйте по IP в журнале HTTP.';
  const selected=q.jobs.filter(j=>j.sn===sn).reverse();
  $('queue').disabled=submitting||!sn;
  $('probe').disabled=submitting||!sn||selected.some(j=>j.kind==='probe'&&['queued','sent426'].includes(j.state));
  $('jobEmpty').hidden=selected.length>0;
  $('jobRows').replaceChildren(...selected.map(j=>{
    const tr=el('tr');
    const archive=j.kind==='archive';
    for (const v of ['№'+j.id+' · '+(archive?'Архив':'426'),archive?j.startdt+' — '+j.enddt:'—',labels[j.state],archive?j.packets:'—',stamp(j.updated),j.peer||'—'])tr.append(el('td',v));
    const td=el('td');
    if (['queued','offered','sent426'].includes(j.state)){
      td.append(button('Отменить',()=>changeJob({kind:'cancel',id:j.id})));
    }
    td.append(button('JSON',()=>show('Задание №'+j.id,sn,pretty(j))));
    tr.append(td);
    return tr;
  }));
  const reports=q.reports.filter(r=>r.sn===sn).reverse();
  $('reports').replaceChildren(...reports.map(r=>el('p',stamp(r.at)+' · '+r.peer+' · '+['Не обработано','Получено','Завершено'][r.status]+' · MD5 '+(r.md5||'—'))));
  if(!reports.length)$('reports').textContent='Уведомлений пока нет.';
}
function jobNotice(text,err=false){
  $('jobMessage').textContent=text;
  $('jobMessage').className=err?'red':'';
}
async function changeJob(input){
  if(submitting)return;
  const mode=$('mode').value;
  const sn=$('target').value;
  if(!sn)return;
  if(input.kind==='archive' && (!input.startdt || !input.enddt || input.startdt>=input.enddt)){
    jobNotice('Начало и конец обязательны. Конец должен быть позже начала.',true);return;
  }
  const msg=input.kind==='probe'?'Однократно ответить 426 на следующий успешный POST /realdata?':
    input.kind==='cancel'?'Снять задание с сервера? Уже выданное задание может продолжить выполняться.':
    'Запросить интервал '+input.startdt+' — '+input.enddt+'?';
  if(!mode && !confirm(sn+' · '+msg))return;
  submitting=true;
  renderJobs();
  try{
    const r=await fetch(endpoint('jobs'),{method:'POST',headers:{'Content-Type':'application/json','X-BMS-Panel':'1'},body:JSON.stringify({...input,sn})});
    if(!r.ok)throw Error((await r.json()).error);
    if(mode===$('mode').value)jobNotice(sn+' · '+(input.kind==='cancel'?'Задание снято с очереди.':'Задание добавлено. Ожидается запрос к серверу.'));
  }catch(e){jobNotice(e.message,true)}
  finally{submitting=false;renderJobs();await refresh()}
}
$('target').onchange=()=>{jobNotice('');renderJobs()};
$('queue').onclick=()=>changeJob({kind:'archive',startdt:asBMS($('start').value),enddt:asBMS($('end').value)});
$('probe').onclick=()=>changeJob({kind:'probe'});
function saveJSON(name,obj){
  const url=URL.createObjectURL(new Blob([pretty(obj)],{type:'application/json'}));
  const link=el('a');link.href=url;link.download=name+'.json';link.click();
  setTimeout(()=>URL.revokeObjectURL(url),5000);
}
$('exportJobs').onclick=()=>saveJSON('bms-jobs',{jobs:data.jobs,requests:data.requests,recall:data.recall});
$('download').onclick=()=>saveJSON(tab,data[tab]);

choose(0);
select('requests');
