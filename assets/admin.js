'use strict';

function inventoryMenu() {
  clear('Inventory');
  const menu = el('div', '');
  menu.className = 'inventory-menu';
  btn('View Inventory', () => recordList('Inventory', '/admin/inventory'), menu);
  btn('Add Product', addProductForm, menu);
}

function fieldLabel(key) {
  return key.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/_/g, ' ')
    .replace(/\s*paise$/i, '').replace(/^./, c => c.toUpperCase());
}

function displayValue(key, value) {
  if (value == null || value === '' || String(value).startsWith('0001-01-01')) return '—';
  if (/paise$/i.test(key)) return money(value);
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (typeof value === 'string' && /^\d{4}-\d\d-\d\dT/.test(value))
    return new Date(value).toLocaleString('en-IN');
  return String(value).replace(key.toLowerCase()==='status' ? /_/g : /$^/, ' ');
}

function displayDetails(data, parent) {
  if (Array.isArray(data)) {
    if (!data.length) el('p', 'No records.', parent);
    for (const row of data) displayDetails(row, el('article', '', parent));
    return;
  }
  if (!data || typeof data !== 'object') { el('p', data ?? '—', parent); return; }
  const list = el('dl', '', parent);
  list.className = 'detail-list';
  for (const [key, value] of Object.entries(data)) {
    if (value && typeof value === 'object' && 'id' in value && !value.id) continue;
    el('dt', fieldLabel(key), list);
    const cell = el('dd', '', list);
    if (value && typeof value === 'object') displayDetails(value, cell);
    else cell.textContent = displayValue(key, value);
  }
}

const recordFields = {
  Inventory: ['name','sku','category','price_paise','quantity','status'],
  Customers: ['name','email','active','created_at'],
  Payments: ['id','OrderID','Method','AmountPaise','Status','Reference','updated_at'],
  'Admin orders': ['id','UserID','Status','TotalPaise','DeliveryAddress','created_at'],
  Sales: ['day','orders','gross_paise'],
  'Admin returns': ['id','OrderItemID','Reason','Status','AdminNote','created_at'],
  'Admin refunds': ['id','ReturnRequestID','AmountPaise','Status','Reference'],
  'Admin reviews': ['id','UserID','ProductID','Rating','Comment','hidden'],
  'Delivery areas': ['PostalCode','ChargePaise','Active'],
  Coupons: ['Code','DiscountPercent','ExpiresAt','Active']
};
async function recordList(title,path,page=1,search='') {
  clear(title);
  const view = el('div','');
  const params = new URLSearchParams({page_size:'10',page:String(page)});
  if(title==='Inventory') {
    btn('Add Product',addProductForm,view);
    const filters=el('form','',view);
    filters.setAttribute('role','search');
    const label=el('label','Search by product name ',filters);
    const input=el('input','',label);
    input.type='search';
    input.maxLength=200;
    input.value=search;
    input.placeholder='Enter product name';
    el('button','Search',filters).type='submit';
    if(search) {
      params.set('search',search);
      btn('Clear search',()=>recordList(title,path),filters);
    }
    filters.onsubmit=event=>{
      event.preventDefault();
      run(()=>recordList(title,path,1,input.value.trim()));
    };
  }
  const local = title==='Sales';
  const data = await api(local ? path : path+'?'+params);
  if(!view.isConnected) return;
  let rows = Array.isArray(data) ? data : data.items;
  if(local) rows=rows.slice().reverse().slice((page-1)*10);
  const hasNext = data.total !== undefined ? page*10<data.total : rows.length>10;
  rows=rows.slice(0,10).map(row=>row.review ? {...row.review,hidden:row.hidden} : row);
  if(!rows.length) el('p',search ? 'No products match your search.' : 'No records to show.',view);
  else {
    const wrap=el('div','',view); wrap.className='record-table';
    const table=el('table','',wrap);
    const head=el('tr','',el('thead','',table));
    const columns=recordFields[title] || Object.keys(rows[0]).filter(k=>typeof rows[0][k]!=='object');
    for(const key of columns) el('th',fieldLabel(key),head).scope='col';
    el('th','Details',head).scope='col';
    const body=el('tbody','',table);
    for(const row of rows) {
      const tr=el('tr','',body);
      for(const key of columns) el('td',displayValue(key,row[key]),tr);
      const details=el('details','',el('td','',tr));
      el('summary','View',details);
      displayDetails(row,details);
    }
  }
  const nav=el('div','',view);nav.className='page-controls';
  btn('Previous',()=>recordList(title,path,page-1,search),nav).disabled=page===1;
  el('span','Page '+page+(data.total!==undefined?' of '+Math.max(1,Math.ceil(data.total/10)):''),nav);
  btn('Next',()=>recordList(title,path,page+1,search),nav).disabled=!hasNext;
}

async function readPhoto(file) {
  if(!file) return '';
  const bitmap=await createImageBitmap(file);
  try {
    const scale=Math.min(1,900/Math.max(bitmap.width,bitmap.height));
    const canvas=document.createElement('canvas');
    canvas.width=Math.max(1,Math.round(bitmap.width*scale));
    canvas.height=Math.max(1,Math.round(bitmap.height*scale));
    const ctx=canvas.getContext('2d');
    ctx.fillStyle='white';ctx.fillRect(0,0,canvas.width,canvas.height);
    ctx.drawImage(bitmap,0,0,canvas.width,canvas.height);
    const image=canvas.toDataURL('image/jpeg',0.78);
    if(image.length>750000) throw Error('Please select a smaller image.');
    return image;
  } finally { bitmap.close(); }
}

async function addProductForm() {
  clear('Add Product');
  const f=el('form','');f.className='product-editor';
  function field(label,name,type,attrs={}) {
    const wrapper=el('label',label,f);
    const input=el(type==='select'||type==='textarea'?type:'input','',wrapper);
    if(input.tagName==='INPUT') input.type=type;
    input.name=name; Object.assign(input,attrs);return input;
  }
  const name=field('Product name','name','text',{required:true,maxLength:200});
  const category=field('Category','category','select',{required:true});
  const first=el('option','Select category',category);first.value='';
  const sku=field('SKU','sku','text',{required:true,maxLength:80});
  const price=field('Selling price (₹)','price','number',{required:true,min:'0',max:'10000000',step:'0.01'});
  const quantity=field('Opening quantity','quantity','number',{required:true,min:'0',max:'1000000000',step:'1',value:'0'});
  const photo=field('Product image','photo','file',{accept:'image/jpeg,image/png,image/webp'});
  const description=field('Description','description','textarea',{maxLength:10000,rows:3});
  const submit=el('button','Save product',f);submit.type='submit';submit.disabled=true;
  btn('View Inventory',()=>recordList('Inventory','/admin/inventory'),f);
  for(const c of await api('/categories')) el('option',c.name,category).value=c.id;
  submit.disabled=false;
  f.onsubmit=e=>{e.preventDefault();if(submit.disabled)return;submit.disabled=true;run(async()=>{
    try {
      await api('/admin/products','POST',{name:name.value.trim(),sku:sku.value.trim(),
        category_id:Number(category.value),price_paise:Math.round(Number(price.value)*100),
        quantity:Number(quantity.value),description:description.value.trim(),image:await readPhoto(photo.files[0])});
      $('message').textContent=name.value+' added to inventory.';
      await recordList('Inventory','/admin/inventory');
    } finally { submit.disabled=false; }
  });};
}
