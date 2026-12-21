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
  requests: ['Журнал HTTP', 'Время|Метод|Путь|HTTP|мс|Источник|Ошибка'],
  gateways: ['Шлюзы', 'Серийный номер|Название|Версия ПО|Объект|Владелец|Помещение'],
  devices: ['Устройства', 'Шлюз|Канал|ID|Название|Описание'],
  realdata: ['Показания', 'Время BMS|Шлюз|Канал|ID|Точка|Параметр|Значение|Ед.'],
  alarms: ['Аварии', 'Время BMS|Шлюз|Канал|ID|Точка|Значение|Порог|Тип|Событие'],
  health: ['Состояние', 'Проверка|Результат'],
  api: ['Тест API']
};
let tab = 'requests', page = 0, data = {}, rows = [], pending = false;
const limit = 50;
function select(key) {
  tab = key;
  page = 0;
  $('search').value = '';
  $('viewer').hidden = key === 'api';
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
    ['Ошибки HTTP', logs.filter(x => x.status >= 400).length, 'requests']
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
  const current = tab, mode = $('mode').value;
  try {
    const keys = new Set(['requests','devices','gateways','health']);
    if (current !== 'api') keys.add(current);
    const pairs = await Promise.all([...keys].map(async k => {
      const r = await fetch(endpoint(k), {cache:'no-store'});
      if (!r.ok) throw Error(r.status);
      return [k,await r.json()];
    }));
    if (mode !== $('mode').value) return;
    Object.assign(data,Object.fromEntries(pairs));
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
      if ($('onlyErrors').checked && r.status<400) continue;
      add([stamp(r.at),r.method,r.path,r.status,r.duration_ms,r.remote,r.error],r);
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
      if (tab==='requests' && i===3) td.append(el('span',text,v>=400?'badge bad':'badge'));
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
  data={}; page=0;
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
    (i>=6?'Заглушка без реальных заданий.':verb==='GET'?'Для тестового чтения сначала выполните POST с тем же номером. Для реальных данных выберите номер своего шлюза.':'Запрос не отправляется на оборудование.');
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
choose(0);
select('requests');
